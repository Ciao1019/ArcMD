package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"image"
	"image/draw"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/fsutil"
	"github.com/Ciao1019/ArcMD/internal/imagecodec"
	"github.com/egoist/mygo/ui"
)

const (
	// Poster thumbnail target dimensions (longest edge in pixels).
	cardThumbGridSide  = 512
	cardThumbStripSide = 160

	// Memory and disk cache bounds.
	defaultCardThumbMemBudget     int64 = 24 << 20 // 24 MiB decoded poster thumbnails in RAM
	defaultCardThumbMemMaxEntries       = 256
	defaultCardThumbDiskBudget    int64 = 64 << 20 // 64 MiB atomic disposable disk cache
	defaultCardThumbDiskMaxFiles        = 2048

	cardThumbDiskMagic          = "ARCMCTH1"
	cardThumbDiskVersion uint32 = 1
	cardThumbDiskHeadLen        = 8 + 4 + 4 + 4 + 4 + 8 + 8 + sha256.Size + 4 // 76 bytes
	cardThumbDiskMaxFile int64  = 8 << 20

	cardThumbMaxQueuedTotal    = 64
	cardThumbMaxQueuedPrefetch = 24
	cardThumbPruneInterval     = 32
)

var cardThumbAllBuckets = [...]int{cardThumbGridSide, cardThumbStripSide}

type cardThumbPriority uint8

const (
	cardThumbPriPrefetch cardThumbPriority = iota
	cardThumbPriStrip
	cardThumbPriVisible
)

type cardThumbKey struct {
	canonPath string
	maxSide   int
}

type cardThumbMemEntry struct {
	key     cardThumbKey
	modNano int64
	size    int64
	fileGen uint64
	bytes   int64
	res     editor.ImageResource
	prev    *cardThumbMemEntry
	next    *cardThumbMemEntry
}

type cardThumbJob struct {
	key         cardThumbKey
	full        string
	local       bool
	modNano     int64
	size        int64
	fileGen     uint64
	priority    cardThumbPriority
	viewportGen uint64
	seq         uint64
	started     bool
	cancelled   bool
	isStale     func() bool
	dropped     []*atomic.Bool
	waiters     []func(editor.ImageResource)
}

// Cancellation can happen on a worker. Let the next paint retry without
// touching the UI or leaving a loading placeholder behind.
func (j *cardThumbJob) cancel() {
	j.cancelled = true
	for _, flag := range j.dropped {
		flag.Store(true)
	}
}

type cardThumbRequest struct {
	full        string
	local       bool
	maxSide     int
	modNano     int64
	size        int64
	priority    cardThumbPriority
	viewportGen uint64
	isStale     func() bool
	dropped     *atomic.Bool
	onDone      func(editor.ImageResource)
}

type cardThumbStats struct {
	memHits      uint64
	diskHits     uint64
	decodes      uint64
	coalesced    uint64
	cancelled    uint64
	staleDropped uint64
}

// cardThumbManager provides byte-limited in-memory poster thumbnails, a
// bounded versioned disposable atomic disk cache under ConfigDir/cache, and a
// bounded on-demand priority worker queue with duplicate coalescing and stale
// cancellation.
type cardThumbManager struct {
	mu            sync.Mutex
	cond          *sync.Cond
	diskDir       string
	memBudget     int64
	memMaxEntries int
	diskBudget    int64
	diskMaxFiles  int
	maxWorkers    int

	mem      map[cardThumbKey]*cardThumbMemEntry
	lruHead  *cardThumbMemEntry // most recently used
	lruTail  *cardThumbMemEntry // least recently used
	memBytes int64

	fileGen     map[string]uint64
	diskWrites  int
	viewportGen uint64
	jobSeq      uint64

	pending  []cardPrefetchSource
	probing  bool
	queue    []*cardThumbJob
	inflight map[cardThumbKey]*cardThumbJob
	workers  int
	closed   bool

	// Optional test hook invoked right before decoding on a worker.
	beforeDecode func(full string, pri cardThumbPriority)
	stats        cardThumbStats
}

func newCardThumbManager(configDir string) *cardThumbManager {
	diskDir := ""
	if strings.TrimSpace(configDir) != "" {
		diskDir = filepath.Join(configDir, "cache", "card-thumbs", "v1")
	}
	workers := min(4, max(2, runtime.GOMAXPROCS(0)/2))
	m := &cardThumbManager{
		diskDir:       diskDir,
		diskWrites:    cardThumbPruneInterval - 1, // Also prune in short sessions.
		memBudget:     defaultCardThumbMemBudget,
		memMaxEntries: defaultCardThumbMemMaxEntries,
		diskBudget:    defaultCardThumbDiskBudget,
		diskMaxFiles:  defaultCardThumbDiskMaxFiles,
		maxWorkers:    workers,
		mem:           make(map[cardThumbKey]*cardThumbMemEntry),
		fileGen:       make(map[string]uint64),
		inflight:      make(map[cardThumbKey]*cardThumbJob),
	}
	m.cond = sync.NewCond(&m.mu)
	return m
}

func (a *App) cardThumbMgr() *cardThumbManager {
	if a.cardThumbs == nil {
		a.cardThumbs = newCardThumbManager(a.cfg.ConfigDir)
	}
	return a.cardThumbs
}

func (m *cardThumbManager) canonKey(full string) string {
	if full == "" {
		return ""
	}
	return canonicalPath(full)
}

func (m *cardThumbManager) fileGenLocked(canon string) uint64 {
	return m.fileGen[canon]
}

// Lookup returns a cached memory thumbnail if fresh for (modNano, size).
// For strip requests, an already-resident grid thumbnail is reused directly.
func (m *cardThumbManager) Lookup(full string, maxSide int, modNano, size int64) (editor.ImageResource, bool) {
	if m == nil || full == "" {
		return editor.ImageResource{}, false
	}
	canon := m.canonKey(full)
	m.mu.Lock()
	defer m.mu.Unlock()
	gen := m.fileGenLocked(canon)
	if ent := m.lookupLocked(cardThumbKey{canon, maxSide}, modNano, size, gen); ent != nil {
		m.stats.memHits++
		return ent.res, true
	}
	if maxSide < cardThumbGridSide {
		if ent := m.lookupLocked(cardThumbKey{canon, cardThumbGridSide}, modNano, size, gen); ent != nil {
			m.stats.memHits++
			return ent.res, true
		}
	}
	return editor.ImageResource{}, false
}

// LookupFallback returns the highest-resolution poster thumbnail currently
// resident in memory for full so full-quality views (detail, picker, lightbox)
// can paint an immediate preview while decoding full resolution.
func (m *cardThumbManager) LookupFallback(full string, modNano, size int64) (editor.ImageResource, bool) {
	if m == nil || full == "" {
		return editor.ImageResource{}, false
	}
	canon := m.canonKey(full)
	m.mu.Lock()
	defer m.mu.Unlock()
	gen := m.fileGenLocked(canon)
	for _, side := range cardThumbAllBuckets {
		if ent := m.lookupLocked(cardThumbKey{canon, side}, modNano, size, gen); ent != nil && ent.res.HasVisual() {
			return ent.res, true
		}
	}
	return editor.ImageResource{}, false
}

func (m *cardThumbManager) lookupLocked(key cardThumbKey, modNano, size int64, gen uint64) *cardThumbMemEntry {
	ent, ok := m.mem[key]
	if !ok {
		return nil
	}
	if ent.modNano != modNano || ent.size != size || ent.fileGen != gen {
		m.removeMemLocked(ent)
		return nil
	}
	m.promoteLocked(ent)
	return ent
}

func (m *cardThumbManager) putMemLocked(key cardThumbKey, modNano, size int64, gen uint64, res editor.ImageResource) {
	if prev, ok := m.mem[key]; ok {
		m.removeMemLocked(prev)
	}
	b := bitmapBytes(res)
	ent := &cardThumbMemEntry{
		key:     key,
		modNano: modNano,
		size:    size,
		fileGen: gen,
		bytes:   b,
		res:     res,
	}
	m.mem[key] = ent
	m.memBytes += b
	m.pushFrontLocked(ent)
	m.evictMemLocked()
}

func (m *cardThumbManager) pushFrontLocked(ent *cardThumbMemEntry) {
	ent.prev = nil
	ent.next = m.lruHead
	if m.lruHead != nil {
		m.lruHead.prev = ent
	} else {
		m.lruTail = ent
	}
	m.lruHead = ent
}

func (m *cardThumbManager) promoteLocked(ent *cardThumbMemEntry) {
	if m.lruHead == ent {
		return
	}
	if ent.prev != nil {
		ent.prev.next = ent.next
	}
	if ent.next != nil {
		ent.next.prev = ent.prev
	} else {
		m.lruTail = ent.prev
	}
	m.pushFrontLocked(ent)
}

func (m *cardThumbManager) removeMemLocked(ent *cardThumbMemEntry) {
	delete(m.mem, ent.key)
	m.memBytes -= ent.bytes
	if ent.prev != nil {
		ent.prev.next = ent.next
	} else {
		m.lruHead = ent.next
	}
	if ent.next != nil {
		ent.next.prev = ent.prev
	} else {
		m.lruTail = ent.prev
	}
	ent.prev, ent.next = nil, nil
}

func (m *cardThumbManager) evictMemLocked() {
	for m.lruTail != nil && (m.memBytes > m.memBudget || len(m.mem) > m.memMaxEntries) {
		if len(m.mem) <= 1 && m.memBytes > m.memBudget {
			// Still evict a single entry if it somehow exceeds the entire budget.
			m.removeMemLocked(m.lruTail)
			break
		}
		m.removeMemLocked(m.lruTail)
	}
}

// NextViewportGen advances the viewport epoch used to prioritize current
// visible work and cancel stale queued prefetch/offscreen jobs.
func (m *cardThumbManager) NextViewportGen() uint64 {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	m.viewportGen++
	gen := m.viewportGen
	m.mu.Unlock()
	return gen
}

func (m *cardThumbManager) CurrentViewportGen() uint64 {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	gen := m.viewportGen
	m.mu.Unlock()
	return gen
}

// CancelStale cancels queued prefetch jobs older than minViewportGen and any
// queued jobs whose isStale predicate reports true.
func (m *cardThumbManager) CancelStale(minViewportGen uint64, cancelAllQueued bool) {
	if m == nil {
		return
	}
	m.mu.Lock()
	if minViewportGen > m.viewportGen {
		m.viewportGen = minViewportGen
	}
	kept := m.queue[:0]
	for _, job := range m.queue {
		drop := job.cancelled || cancelAllQueued ||
			(job.priority == cardThumbPriPrefetch && job.viewportGen < minViewportGen) ||
			(job.isStale != nil && job.isStale())
		if drop {
			job.cancel()
			if cur, ok := m.inflight[job.key]; ok && cur == job {
				delete(m.inflight, job.key)
			}
			m.stats.cancelled++
			continue
		}
		kept = append(kept, job)
	}
	clear(m.queue[len(kept):])
	m.queue = kept
	m.mu.Unlock()
}

// InvalidateFile drops all cached thumbnails (memory and disk) for full,
// cancels queued jobs, and advances full's generation so any in-flight decode
// is dropped before committing stale data.
func (m *cardThumbManager) InvalidateFile(full string) {
	if m == nil || full == "" {
		return
	}
	canon := m.canonKey(full)
	m.mu.Lock()
	m.fileGen[canon]++
	for _, side := range cardThumbAllBuckets {
		key := cardThumbKey{canon, side}
		if ent, ok := m.mem[key]; ok {
			m.removeMemLocked(ent)
		}
		if job, ok := m.inflight[key]; ok {
			job.cancel()
			delete(m.inflight, key)
			if !job.started {
				m.removeQueuedLocked(job)
				m.stats.cancelled++
			}
		}
	}
	diskDir := m.diskDir
	m.mu.Unlock()

	if diskDir != "" {
		for _, side := range cardThumbAllBuckets {
			_ = os.Remove(cardThumbDiskPath(diskDir, canon, side))
		}
	}
}

// InvalidateSpace invalidates all cached thumbnails whose source file lies
// within spaceRoot (or every cached thumbnail when spaceRoot is empty).
func (m *cardThumbManager) InvalidateSpace(spaceRoot string) {
	if m == nil {
		return
	}
	canonRoot := ""
	if spaceRoot != "" {
		canonRoot = canonicalPath(spaceRoot)
	}
	matches := func(canonPath string) bool {
		if canonRoot == "" {
			return true
		}
		return sameOrChildOSPath(canonPath, canonRoot)
	}

	var diskToRemove []string
	m.mu.Lock()
	diskDir := m.diskDir
	for key, ent := range m.mem {
		if matches(key.canonPath) {
			m.removeMemLocked(ent)
			m.fileGen[key.canonPath]++
			if diskDir != "" {
				diskToRemove = append(diskToRemove, cardThumbDiskPath(diskDir, key.canonPath, key.maxSide))
			}
		}
	}
	for key, job := range m.inflight {
		if matches(key.canonPath) {
			job.cancel()
			delete(m.inflight, key)
			m.fileGen[key.canonPath]++
			if !job.started {
				m.removeQueuedLocked(job)
				m.stats.cancelled++
			}
		}
	}
	if canonRoot == "" {
		for p := range m.fileGen {
			m.fileGen[p]++
		}
	}
	m.mu.Unlock()

	if canonRoot == "" && diskDir != "" {
		pruneDiskCardThumbDir(diskDir, 0, 0)
		return
	}
	for _, p := range diskToRemove {
		_ = os.Remove(p)
	}
}

// Flush waits for all active and queued thumbnail jobs to finish.
func (m *cardThumbManager) Flush() {
	if m == nil {
		return
	}
	m.mu.Lock()
	for m.probing || m.workers > 0 || len(m.queue) > 0 {
		m.cond.Wait()
	}
	m.mu.Unlock()
}

// Close cancels queued jobs, stops accepting new async work, and waits for
// running workers to finish.
func (m *cardThumbManager) Close() {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.closed = true
	for _, job := range m.queue {
		job.cancel()
	}
	m.queue = nil
	for _, job := range m.inflight {
		job.cancel()
	}
	clear(m.inflight)
	for m.probing || m.workers > 0 {
		m.cond.Wait()
	}
	m.mu.Unlock()
}

func (m *cardThumbManager) removeQueuedLocked(target *cardThumbJob) {
	for i, j := range m.queue {
		if j == target {
			m.queue = slices.Delete(m.queue, i, i+1)
			return
		}
	}
}

// DecodeSync decodes (or loads from memory/disk cache) a poster thumbnail
// synchronously without spawning worker goroutines.
func (m *cardThumbManager) DecodeSync(full string, local bool, maxSide int, modNano, size int64) editor.ImageResource {
	if m == nil {
		return decodeLocalImageThumbScaled(full, local, maxSide)
	}
	if res, ok := m.Lookup(full, maxSide, modNano, size); ok {
		return res
	}
	canon := m.canonKey(full)
	m.mu.Lock()
	gen := m.fileGenLocked(canon)
	diskDir := m.diskDir
	m.mu.Unlock()

	res, diskHit := m.loadOrDecodeThumb(canon, full, local, maxSide, modNano, size, gen, diskDir)
	m.mu.Lock()
	if diskHit {
		m.stats.diskHits++
	} else if res.HasVisual() {
		m.stats.decodes++
	}
	if (res.HasVisual() || maxSide == cardThumbStripSide) && m.fileGenLocked(canon) == gen {
		m.putMemLocked(cardThumbKey{canon, maxSide}, modNano, size, gen, res)
	}
	m.mu.Unlock()
	return res
}

// Enqueue schedules an asynchronous poster thumbnail decode with duplicate
// coalescing, priority scheduling (Visible > Strip > Prefetch), and bounded
// queueing. Returns true if a job was queued or coalesced.
func (m *cardThumbManager) Enqueue(req cardThumbRequest) bool {
	if m == nil || req.full == "" || req.maxSide <= 0 {
		return false
	}
	canon := m.canonKey(req.full)
	key := cardThumbKey{canon, req.maxSide}

	m.mu.Lock()
	if m.closed || req.priority == cardThumbPriPrefetch && req.viewportGen < m.viewportGen {
		m.mu.Unlock()
		return false
	}
	gen := m.fileGenLocked(canon)
	// Fast-path: check memory again under the same lock.
	if ent := m.lookupLocked(key, req.modNano, req.size, gen); ent != nil {
		m.stats.memHits++
		res := ent.res
		m.mu.Unlock()
		if req.onDone != nil {
			req.onDone(res)
		}
		return true
	}
	if req.maxSide < cardThumbGridSide {
		if ent := m.lookupLocked(cardThumbKey{canon, cardThumbGridSide}, req.modNano, req.size, gen); ent != nil {
			m.stats.memHits++
			res := ent.res
			m.mu.Unlock()
			if req.onDone != nil {
				req.onDone(res)
			}
			return true
		}
	}

	if existing, ok := m.inflight[key]; ok && !existing.cancelled {
		if existing.modNano == req.modNano && existing.size == req.size && existing.fileGen == gen {
			if req.priority > existing.priority {
				existing.priority = req.priority
			}
			if req.viewportGen > existing.viewportGen {
				existing.viewportGen = req.viewportGen
			}
			// One tile unmounting cannot cancel a decode shared with another
			// tile. Individual callbacks check their own lifetime on delivery.
			existing.isStale = nil
			if req.dropped != nil {
				existing.dropped = append(existing.dropped, req.dropped)
			}
			if req.onDone != nil {
				existing.waiters = append(existing.waiters, req.onDone)
			}
			m.stats.coalesced++
			m.mu.Unlock()
			return true
		}
		// Existing job is for an older version of the file; supersede it.
		existing.cancel()
		if !existing.started {
			m.removeQueuedLocked(existing)
			m.stats.cancelled++
		}
		delete(m.inflight, key)
	}

	// Enforce prefetch queue bound before adding another prefetch job.
	if req.priority == cardThumbPriPrefetch {
		prefetchCount := 0
		for _, qj := range m.queue {
			if qj.priority == cardThumbPriPrefetch {
				prefetchCount++
			}
		}
		for prefetchCount >= cardThumbMaxQueuedPrefetch {
			if !m.dropLowestLocked(cardThumbPriPrefetch) {
				break
			}
			prefetchCount--
		}
	}
	for len(m.queue) >= cardThumbMaxQueuedTotal {
		if !m.dropLowestLocked(cardThumbPriPrefetch) {
			// Visible jobs already own placeholders. Retry on the next paint.
			m.mu.Unlock()
			return false
		}
	}

	m.jobSeq++
	job := &cardThumbJob{
		key:         key,
		full:        req.full,
		local:       req.local,
		modNano:     req.modNano,
		size:        req.size,
		fileGen:     gen,
		priority:    req.priority,
		viewportGen: req.viewportGen,
		seq:         m.jobSeq,
		isStale:     req.isStale,
	}
	if req.onDone != nil {
		job.waiters = []func(editor.ImageResource){req.onDone}
	}
	if req.dropped != nil {
		job.dropped = append(job.dropped, req.dropped)
	}
	m.inflight[key] = job
	m.queue = append(m.queue, job)
	if m.workers < m.maxWorkers {
		m.workers++
		go m.runWorker()
	}
	m.mu.Unlock()
	return true
}

func (m *cardThumbManager) dropLowestLocked(maxPri cardThumbPriority) bool {
	victim := -1
	for i, j := range m.queue {
		if j.priority > maxPri {
			continue
		}
		if victim < 0 ||
			j.priority < m.queue[victim].priority ||
			(j.priority == m.queue[victim].priority && j.viewportGen < m.queue[victim].viewportGen) ||
			(j.priority == m.queue[victim].priority && j.viewportGen == m.queue[victim].viewportGen && j.seq < m.queue[victim].seq) {
			victim = i
		}
	}
	if victim < 0 {
		return false
	}
	j := m.queue[victim]
	m.queue = slices.Delete(m.queue, victim, victim+1)
	j.cancel()
	if cur, ok := m.inflight[j.key]; ok && cur == j {
		delete(m.inflight, j.key)
	}
	m.stats.cancelled++
	return true
}

func (m *cardThumbManager) popBestLocked() *cardThumbJob {
	if len(m.queue) == 0 {
		return nil
	}
	best := 0
	for i := 1; i < len(m.queue); i++ {
		a, b := m.queue[i], m.queue[best]
		if a.priority > b.priority ||
			(a.priority == b.priority && a.viewportGen > b.viewportGen) ||
			(a.priority == b.priority && a.viewportGen == b.viewportGen && a.seq > b.seq) {
			best = i
		}
	}
	job := m.queue[best]
	m.queue = slices.Delete(m.queue, best, best+1)
	job.started = true
	return job
}

func (m *cardThumbManager) runWorker() {
	for {
		m.mu.Lock()
		if m.closed {
			m.workers--
			if m.workers == 0 {
				m.cond.Broadcast()
			}
			m.mu.Unlock()
			return
		}
		job := m.popBestLocked()
		if job == nil {
			m.workers--
			if m.workers == 0 {
				m.cond.Broadcast()
			}
			m.mu.Unlock()
			return
		}
		stale := job.cancelled ||
			m.fileGenLocked(job.key.canonPath) != job.fileGen ||
			(job.priority == cardThumbPriPrefetch && job.viewportGen < m.viewportGen) ||
			(job.isStale != nil && job.isStale())
		if stale {
			job.cancel()
			if cur, ok := m.inflight[job.key]; ok && cur == job {
				delete(m.inflight, job.key)
			}
			m.stats.cancelled++
			m.mu.Unlock()
			continue
		}
		diskDir := m.diskDir
		hook := m.beforeDecode
		pri := job.priority
		m.mu.Unlock()

		if hook != nil {
			hook(job.full, pri)
		}

		res, diskHit := m.loadOrDecodeThumb(job.key.canonPath, job.full, job.local, job.key.maxSide, job.modNano, job.size, job.fileGen, diskDir)

		m.mu.Lock()
		curGen := m.fileGenLocked(job.key.canonPath)
		invalid := m.closed || job.cancelled || curGen != job.fileGen
		if cur, ok := m.inflight[job.key]; ok && cur == job {
			delete(m.inflight, job.key)
		}
		if invalid {
			m.stats.staleDropped++
			m.mu.Unlock()
			continue
		}
		if diskHit {
			m.stats.diskHits++
		} else if res.HasVisual() {
			m.stats.decodes++
		}
		if res.HasVisual() {
			res.LoadedAt = time.Now()
		}
		// Keep failed strip decodes in the bounded cache too. Otherwise the
		// completion repaint schedules the same broken image indefinitely.
		if res.HasVisual() || job.key.maxSide == cardThumbStripSide {
			m.putMemLocked(job.key, job.modNano, job.size, job.fileGen, res)
		}
		waiters := job.waiters
		job.waiters = nil
		m.mu.Unlock()

		for _, fn := range waiters {
			if fn != nil {
				fn(res)
			}
		}
	}
}

func (m *cardThumbManager) loadOrDecodeThumb(canon, full string, local bool, maxSide int, modNano, size int64, gen uint64, diskDir string) (editor.ImageResource, bool) {
	if diskDir != "" {
		if res, ok := readDiskCardThumb(diskDir, canon, full, local, maxSide, modNano, size); ok {
			return res, true
		}
	}
	res, payload, srcDigest := decodeCardThumbAndPayload(full, local, maxSide, diskDir != "")
	if diskDir != "" && len(payload) > 0 && res.HasVisual() && res.SVG == nil {
		// Verify file has not been invalidated while we were decoding before
		// committing the thumbnail to disk.
		m.mu.Lock()
		stillFresh := !m.closed && m.fileGenLocked(canon) == gen
		m.mu.Unlock()
		if stillFresh {
			if err := writeDiskCardThumb(diskDir, canon, maxSide, res.Width, res.Height, modNano, size, srcDigest, payload); err == nil {
				m.maybePruneDisk()
			}
		}
	}
	return res, false
}

func (m *cardThumbManager) maybePruneDisk() {
	m.mu.Lock()
	m.diskWrites++
	shouldPrune := m.diskWrites >= cardThumbPruneInterval
	if shouldPrune {
		m.diskWrites = 0
	}
	diskDir := m.diskDir
	budget := m.diskBudget
	maxFiles := m.diskMaxFiles
	m.mu.Unlock()
	if shouldPrune && diskDir != "" {
		pruneDiskCardThumbDir(diskDir, budget, maxFiles)
	}
}

// --- Disk cache codec, fingerprinting & bounded eviction ---

func cardThumbDiskPath(diskDir, canon string, maxSide int) string {
	h := sha256.New()
	_, _ = h.Write([]byte(canon))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(strconv.Itoa(maxSide)))
	return filepath.Join(diskDir, hex.EncodeToString(h.Sum(nil))+".cth")
}

// cardThumbBytesFingerprint hashes the file length plus 4 KiB windows from
// head, middle, and tail. Files <= 12 KiB are hashed in full, and large files
// detect edits intersecting those windows even when mtime is unchanged.
func cardThumbBytesFingerprint(data []byte) [sha256.Size]byte {
	const win = 4096
	h := sha256.New()
	var lenBuf [8]byte
	binary.LittleEndian.PutUint64(lenBuf[:], uint64(len(data)))
	_, _ = h.Write(lenBuf[:])
	n := len(data)
	if n <= win*3 {
		_, _ = h.Write(data)
	} else {
		_, _ = h.Write(data[:win])
		mid := n/2 - win/2
		_, _ = h.Write(data[mid : mid+win])
		_, _ = h.Write(data[n-win:])
	}
	var sum [sha256.Size]byte
	h.Sum(sum[:0])
	return sum
}

func cardThumbFileFingerprint(full string, size int64) ([sha256.Size]byte, bool) {
	const win = 4096
	var zero [sha256.Size]byte
	if size < 0 {
		return zero, false
	}
	f, err := os.Open(full)
	if err != nil {
		return zero, false
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != size {
		return zero, false
	}
	h := sha256.New()
	var lenBuf [8]byte
	binary.LittleEndian.PutUint64(lenBuf[:], uint64(size))
	_, _ = h.Write(lenBuf[:])
	if size <= win*3 {
		buf := make([]byte, size)
		if _, err := io.ReadFull(f, buf); err != nil {
			return zero, false
		}
		_, _ = h.Write(buf)
	} else {
		var buf [win]byte
		offsets := [3]int64{0, size/2 - win/2, size - win}
		for _, off := range offsets {
			if _, err := f.ReadAt(buf[:], off); err != nil {
				return zero, false
			}
			_, _ = h.Write(buf[:])
		}
	}
	var sum [sha256.Size]byte
	h.Sum(sum[:0])
	return sum, true
}

func readDiskCardThumb(diskDir, canon, full string, local bool, maxSide int, modNano, size int64) (editor.ImageResource, bool) {
	p := cardThumbDiskPath(diskDir, canon, maxSide)
	info, err := os.Lstat(p)
	if err != nil || !info.Mode().IsRegular() || info.Size() < cardThumbDiskHeadLen || info.Size() > cardThumbDiskMaxFile {
		return editor.ImageResource{}, false
	}
	blob, err := os.ReadFile(p)
	if err != nil || len(blob) < cardThumbDiskHeadLen {
		return editor.ImageResource{}, false
	}
	if string(blob[:8]) != cardThumbDiskMagic {
		_ = os.Remove(p)
		return editor.ImageResource{}, false
	}
	ver := binary.LittleEndian.Uint32(blob[8:12])
	side := int(binary.LittleEndian.Uint32(blob[12:16]))
	origW := int(binary.LittleEndian.Uint32(blob[16:20]))
	origH := int(binary.LittleEndian.Uint32(blob[20:24]))
	srcSize := int64(binary.LittleEndian.Uint64(blob[24:32]))
	srcModNano := int64(binary.LittleEndian.Uint64(blob[32:40]))
	var wantDigest [sha256.Size]byte
	copy(wantDigest[:], blob[40:72])
	payloadLen := int(binary.LittleEndian.Uint32(blob[72:76]))
	if ver != cardThumbDiskVersion || side != maxSide || srcSize != size || srcModNano != modNano || cardThumbDiskHeadLen+payloadLen != len(blob) || payloadLen <= 0 {
		_ = os.Remove(p)
		return editor.ImageResource{}, false
	}
	gotDigest, ok := cardThumbFileFingerprint(full, size)
	if !ok || gotDigest != wantDigest {
		_ = os.Remove(p)
		return editor.ImageResource{}, false
	}
	payload := blob[cardThumbDiskHeadLen:]
	bmp, err := editor.DecodeThumbnail(payload, maxSide)
	if err != nil || bmp == nil {
		_ = os.Remove(p)
		return editor.ImageResource{}, false
	}
	if origW <= 0 || origH <= 0 {
		origW, origH = bmp.Size()
	}
	// Refresh mtime occasionally for LRU eviction without hammering disk on every hit.
	if time.Since(info.ModTime()) > time.Hour {
		now := time.Now()
		_ = os.Chtimes(p, now, now)
	}
	return editor.ImageResource{
		Bitmap: bmp,
		Width:  origW,
		Height: origH,
		Local:  local,
	}, true
}

func writeDiskCardThumb(diskDir, canon string, maxSide, origW, origH int, modNano, size int64, srcDigest [sha256.Size]byte, payload []byte) error {
	if diskDir == "" || len(payload) == 0 || int64(cardThumbDiskHeadLen+len(payload)) > cardThumbDiskMaxFile {
		return nil
	}
	if err := os.MkdirAll(diskDir, 0o700); err != nil {
		return err
	}
	blob := make([]byte, cardThumbDiskHeadLen+len(payload))
	copy(blob[:8], cardThumbDiskMagic)
	binary.LittleEndian.PutUint32(blob[8:12], cardThumbDiskVersion)
	binary.LittleEndian.PutUint32(blob[12:16], uint32(maxSide))
	binary.LittleEndian.PutUint32(blob[16:20], uint32(max(0, origW)))
	binary.LittleEndian.PutUint32(blob[20:24], uint32(max(0, origH)))
	binary.LittleEndian.PutUint64(blob[24:32], uint64(size))
	binary.LittleEndian.PutUint64(blob[32:40], uint64(modNano))
	copy(blob[40:72], srcDigest[:])
	binary.LittleEndian.PutUint32(blob[72:76], uint32(len(payload)))
	copy(blob[cardThumbDiskHeadLen:], payload)
	return fsutil.WriteFileAtomicNoSync(cardThumbDiskPath(diskDir, canon, maxSide), blob, 0o600)
}

func pruneDiskCardThumbDir(diskDir string, budget int64, maxFiles int) {
	entries, err := os.ReadDir(diskDir)
	if err != nil {
		return
	}
	type item struct {
		path string
		size int64
		mod  time.Time
	}
	var files []item
	var totalBytes int64
	for _, ent := range entries {
		if !ent.Type().IsRegular() || !strings.HasSuffix(ent.Name(), ".cth") {
			continue
		}
		info, err := ent.Info()
		if err != nil {
			continue
		}
		files = append(files, item{
			path: filepath.Join(diskDir, ent.Name()),
			size: info.Size(),
			mod:  info.ModTime(),
		})
		totalBytes += info.Size()
	}
	if totalBytes <= budget && len(files) <= maxFiles {
		return
	}
	slices.SortFunc(files, func(a, b item) int {
		if a.mod.Before(b.mod) {
			return -1
		}
		if a.mod.After(b.mod) {
			return 1
		}
		return strings.Compare(a.path, b.path)
	})
	targetBytes := budget * 3 / 4
	targetFiles := maxFiles * 3 / 4
	remaining := len(files)
	for _, it := range files {
		if totalBytes <= targetBytes && remaining <= targetFiles {
			break
		}
		if err := os.Remove(it.path); err == nil {
			totalBytes -= it.size
			remaining--
		}
	}
}

func decodeLocalImageThumbScaled(full string, local bool, maxSide int) editor.ImageResource {
	res, _, _ := decodeCardThumbAndPayload(full, local, maxSide, false)
	return res
}

func decodeCardThumbAndPayload(full string, local bool, maxSide int, wantPayload bool) (editor.ImageResource, []byte, [sha256.Size]byte) {
	var zero [sha256.Size]byte
	data, problem, ok := readRegularImageFile(full, maxLocalImageBytes)
	if !ok {
		return editor.ImageResource{Problem: problem, Local: local}, nil, zero
	}
	digest := cardThumbBytesFingerprint(data)

	if looksLikeSVG(data) {
		if svg, err := ui.ParseSVG(data); err == nil {
			adaptive := bytes.Contains(data, []byte("prefers-color-scheme")) || bytes.Contains(data, []byte("currentColor"))
			return editor.RasterizeSVGResource(svg, local, adaptive), nil, digest
		}
		return editor.ImageResource{Problem: editor.ImageUnsupported, Local: local}, nil, digest
	}

	origW, origH := 0, 0
	orient := jpegOrientation(data)
	isAnim := imagecodec.IsAnimatedWebP(data) || bytes.HasPrefix(data, []byte("GIF8"))
	if !imagecodec.IsAnimatedWebP(data) {
		if cfg, _, cfgErr := image.DecodeConfig(bytes.NewReader(data)); cfgErr == nil && cfg.Width > 0 && cfg.Height > 0 {
			origW, origH = cfg.Width, cfg.Height
			if orient >= 5 {
				origW, origH = origH, origW
			}
		}
	}

	// Fast path: memory-only or small already-sized upright still image.
	smallEnough := origW > 0 && origH > 0 && origW <= maxSide && origH <= maxSide && len(data) <= 128<<10 && orient <= 1 && !isAnim
	if !wantPayload || smallEnough {
		bmp, err := editor.DecodeThumbnail(data, maxSide)
		if err != nil {
			return editor.ImageResource{Problem: editor.ImageUnsupported, Local: local}, nil, digest
		}
		if origW <= 0 || origH <= 0 {
			origW, origH = bmp.Size()
		}
		var payload []byte
		if wantPayload && smallEnough {
			payload = data
		}
		return editor.ImageResource{Bitmap: bmp, Width: origW, Height: origH, Local: local}, payload, digest
	}

	// Scale once and reuse the pixels for both the live bitmap and disk poster.
	if origW > 0 && origH > 0 && int64(origW)*int64(origH) > imagecodec.MaxAnimationCanvasPixels {
		return editor.ImageResource{Problem: editor.ImageUnreadable, Local: local}, nil, digest
	}
	img, _, decErr := imagecodec.Decode(bytes.NewReader(data))
	if decErr != nil {
		// Fallback to editor.DecodeThumbnail directly for any format handled
		// only by MyGo's native decoder.
		bmp, err := editor.DecodeThumbnail(data, maxSide)
		if err != nil {
			return editor.ImageResource{Problem: editor.ImageUnsupported, Local: local}, nil, digest
		}
		if origW <= 0 || origH <= 0 {
			origW, origH = bmp.Size()
		}
		return editor.ImageResource{Bitmap: bmp, Width: origW, Height: origH, Local: local}, nil, digest
	}
	img = applyEXIFOrientation(img, orient)
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return editor.ImageResource{Problem: editor.ImageUnsupported, Local: local}, nil, digest
	}
	if origW <= 0 || origH <= 0 {
		origW, origH = w, h
	}
	rgba, ok := img.(*image.RGBA)
	if !ok || b.Min != (image.Point{}) {
		rgba = image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
	}
	dw, dh := w, h
	if side := max(w, h); maxSide > 0 && side > maxSide {
		dw = max(1, int(int64(w)*int64(maxSide)/int64(side)))
		dh = max(1, int(int64(h)*int64(maxSide)/int64(side)))
		rgba = editor.ShrinkRGBA(rgba, dw, dh)
	}
	var pngBuf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&pngBuf, rgba); err != nil {
		bmp := ui.NewBitmap(rgba)
		return editor.ImageResource{Bitmap: bmp, Width: origW, Height: origH, Local: local}, nil, digest
	}
	return editor.ImageResource{Bitmap: ui.NewBitmap(rgba), Width: origW, Height: origH, Local: local}, pngBuf.Bytes(), digest
}
