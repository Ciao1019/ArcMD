package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"math"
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
	xdraw "golang.org/x/image/draw"
)

const (
	// Poster and detail preview target dimensions (longest edge in pixels).
	cardThumbTinySide  = 48
	cardThumbStripSide = 160
	cardThumbGridSide  = 512
	cardDetailTierMin  = 768
	cardDetailTier1024 = 1024
	cardDetailTier1280 = 1280
	cardDetailTierMax  = 1536

	// Memory and disk cache bounds.
	defaultCardThumbMemBudget       int64 = 32 << 20 // 32 MiB grid/strip poster thumbnails
	defaultCardThumbMemMaxEntries         = 384
	defaultCardThumbTinyBudget      int64 = 4 << 20 // 4 MiB tiny blurred previews (32-64px)
	defaultCardThumbTinyMaxEntries        = 512
	defaultCardDetailMemBudget      int64 = 96 << 20  // 96 MiB shared bounded detail previews
	defaultCardDetailMaxRecentCards       = 12        // recent-card LRU depth
	defaultCardThumbDiskBudget      int64 = 256 << 20 // 256 MiB atomic disposable disk cache
	defaultCardThumbDiskMaxFiles          = 4096

	// Huge source threshold for serializing heavy decodes and preferring scaled decode.
	cardThumbHugeFileBytes  int64 = 4 << 20
	cardThumbHugePixels     int64 = 12_000_000
	cardThumbMaxFullRGBAPix int64 = 20_000_000

	cardThumbDiskMagic          = "ARCMCTH1"
	cardThumbDiskVersion uint32 = 1
	cardThumbDiskHeadLen        = 8 + 4 + 4 + 4 + 4 + 8 + 8 + sha256.Size + 4 // 76 bytes
	cardThumbDiskMaxFile int64  = 8 << 20

	cardThumbMaxQueuedTotal    = 96
	cardThumbMaxQueuedPrefetch = 32
	cardThumbPruneInterval     = 32
)

var cardThumbAllBuckets = [...]int{
	cardDetailTierMax,
	cardDetailTier1280,
	cardDetailTier1024,
	cardDetailTierMin,
	cardThumbGridSide,
	cardThumbStripSide,
	cardThumbTinySide,
}

// cardDetailBucket chooses a quantized display tier (~768-1536px) from the
// viewport width and device pixel scale so detail previews stay sharp while
// deduplicating keys across slight layout variations.
func cardDetailBucket(viewportW, scale float32) int {
	if viewportW <= 0 {
		viewportW = 380
	}
	if scale <= 0 {
		scale = 2
	}
	px := int(math.Ceil(float64(viewportW * scale)))
	switch {
	case px <= cardDetailTierMin:
		return cardDetailTierMin
	case px <= cardDetailTier1024:
		return cardDetailTier1024
	case px <= cardDetailTier1280:
		return cardDetailTier1280
	default:
		return cardDetailTierMax
	}
}

func isDetailTier(maxSide int) bool {
	return maxSide >= cardDetailTierMin
}

func isTinyTier(maxSide int) bool {
	return maxSide > 0 && maxSide <= 64
}

type cardThumbPriority uint8

const (
	cardThumbPriPrefetch cardThumbPriority = iota // offscreen overscan background prefetch
	cardThumbPriViewport                          // visible grid cards idle body prefetch
	cardThumbPriHover                             // hovered card body prefetch (~80ms)
	cardThumbPriStrip                             // cover switcher strip
	cardThumbPriVisible                           // current visible grid cover or active detail/picker image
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
	cardKey     string
	local       bool
	modNano     int64
	size        int64
	fileGen     uint64
	priority    cardThumbPriority
	viewportGen uint64
	hoverGen    uint64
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
	cardKey     string
	local       bool
	maxSide     int
	modNano     int64
	size        int64
	priority    cardThumbPriority
	viewportGen uint64
	hoverGen    uint64
	isStale     func() bool
	dropped     *atomic.Bool
	onDone      func(editor.ImageResource)
}

type cardThumbStats struct {
	memHits      uint64
	detailHits   uint64
	tinyHits     uint64
	diskHits     uint64
	decodes      uint64
	coalesced    uint64
	cancelled    uint64
	staleDropped uint64
	detailEvicts uint64
}

type cardDetailMemEntry struct {
	canon   string
	maxSide int
	modNano int64
	size    int64
	fileGen uint64
	bytes   int64
	res     editor.ImageResource
	prev    *cardDetailMemEntry
	next    *cardDetailMemEntry
}

type cardDetailRecentCard struct {
	cardKey string
	images  map[string]struct{}
}

// cardThumbManager provides byte-limited in-memory poster thumbnails, tiny
// blurred previews, shared recent-card LRU detail previews, a bounded
// versioned disposable atomic disk cache under ConfigDir/cache, and a bounded
// on-demand priority worker queue with duplicate coalescing and stale
// cancellation.
type cardThumbManager struct {
	mu            sync.Mutex
	cond          *sync.Cond
	diskDir       string
	memBudget     int64
	memMaxEntries int
	tinyBudget    int64
	tinyMax       int
	detailBudget  int64
	detailMaxCard int
	diskBudget    int64
	diskMaxFiles  int
	maxWorkers    int

	mem      map[cardThumbKey]*cardThumbMemEntry
	lruHead  *cardThumbMemEntry // most recently used
	lruTail  *cardThumbMemEntry // least recently used
	memBytes int64

	tinyMem   map[string]*cardThumbMemEntry
	tinyHead  *cardThumbMemEntry
	tinyTail  *cardThumbMemEntry
	tinyBytes int64

	detailMem     map[string]*cardDetailMemEntry // keyed by canonPath (deduped across cards)
	detailHead    *cardDetailMemEntry
	detailTail    *cardDetailMemEntry
	detailBytes   int64
	recentCards   []cardDetailRecentCard // oldest at 0, MRU at end
	visibleCards  map[string]struct{}
	visibleImages map[string]struct{}

	hugeDecodeSem chan struct{}

	fileGen     map[string]uint64
	diskWrites  int
	viewportGen uint64
	hoverGen    uint64
	jobSeq      uint64

	pending      []cardPrefetchSource
	pendingBody  []cardPrefetchSource
	pendingHover []cardPrefetchSource
	probing      bool
	queue        []*cardThumbJob
	inflight     map[cardThumbKey]*cardThumbJob
	workers      int
	closed       bool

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
		tinyBudget:    defaultCardThumbTinyBudget,
		tinyMax:       defaultCardThumbTinyMaxEntries,
		detailBudget:  defaultCardDetailMemBudget,
		detailMaxCard: defaultCardDetailMaxRecentCards,
		diskBudget:    defaultCardThumbDiskBudget,
		diskMaxFiles:  defaultCardThumbDiskMaxFiles,
		maxWorkers:    workers,
		mem:           make(map[cardThumbKey]*cardThumbMemEntry),
		tinyMem:       make(map[string]*cardThumbMemEntry),
		detailMem:     make(map[string]*cardDetailMemEntry),
		visibleCards:  make(map[string]struct{}),
		visibleImages: make(map[string]struct{}),
		hugeDecodeSem: make(chan struct{}, 1),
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
// For strip/grid requests, an already-resident higher tier (grid or detail)
// is reused directly.
func (m *cardThumbManager) Lookup(full string, maxSide int, modNano, size int64) (editor.ImageResource, bool) {
	if m == nil || full == "" {
		return editor.ImageResource{}, false
	}
	canon := m.canonKey(full)
	m.mu.Lock()
	defer m.mu.Unlock()
	gen := m.fileGenLocked(canon)
	if isDetailTier(maxSide) {
		if ent := m.lookupDetailLocked(canon, maxSide, modNano, size, gen); ent != nil {
			m.stats.detailHits++
			res := ent.res
			res.FromCache = true
			res.IsPreview = false
			return res, true
		}
		return editor.ImageResource{}, false
	}
	if isTinyTier(maxSide) {
		if ent := m.lookupTinyLocked(canon, modNano, size, gen); ent != nil {
			m.stats.tinyHits++
			res := ent.res
			res.FromCache = true
			return res, true
		}
		return editor.ImageResource{}, false
	}
	if ent := m.lookupLocked(cardThumbKey{canon, maxSide}, modNano, size, gen); ent != nil {
		m.stats.memHits++
		res := ent.res
		res.FromCache = true
		return res, true
	}
	if maxSide < cardThumbGridSide {
		if ent := m.lookupLocked(cardThumbKey{canon, cardThumbGridSide}, modNano, size, gen); ent != nil {
			m.stats.memHits++
			res := ent.res
			res.FromCache = true
			return res, true
		}
	}
	// Strip and grid callers can also reuse a warm resident detail preview
	// without triggering a redundant decode or leaving an empty strip slot.
	if ent := m.lookupDetailAnyLocked(canon, modNano, size, gen); ent != nil && ent.res.HasVisual() {
		m.stats.detailHits++
		res := ent.res
		res.FromCache = true
		return res, true
	}
	return editor.ImageResource{}, false
}

// LookupBest returns the highest-resolution cached preview currently resident
// in memory for full (detail >= wantSide -> lower detail -> 512 grid ->
// 160 strip -> 48 tiny blurred). exact is true when the returned bitmap
// already satisfies wantSide (or the source's natural size fits within it).
func (m *cardThumbManager) LookupBest(full string, wantSide int, modNano, size int64) (res editor.ImageResource, exact bool, ok bool) {
	if m == nil || full == "" {
		return editor.ImageResource{}, false, false
	}
	canon := m.canonKey(full)
	m.mu.Lock()
	defer m.mu.Unlock()
	gen := m.fileGenLocked(canon)

	if ent := m.lookupDetailAnyLocked(canon, modNano, size, gen); ent != nil && ent.res.HasVisual() {
		m.stats.detailHits++
		r := ent.res
		r.FromCache = true
		r.Loading = false
		natFits := r.Width > 0 && r.Height > 0 && max(r.Width, r.Height) <= ent.maxSide
		isExact := ent.maxSide >= wantSide || natFits
		r.IsPreview = !isExact
		return r, isExact, true
	}
	for _, side := range []int{cardThumbGridSide, cardThumbStripSide} {
		if ent := m.lookupLocked(cardThumbKey{canon, side}, modNano, size, gen); ent != nil && ent.res.HasVisual() {
			m.stats.memHits++
			r := ent.res
			r.FromCache = true
			r.Loading = false
			natFits := r.Width > 0 && r.Height > 0 && max(r.Width, r.Height) <= side
			isExact := side >= wantSide || natFits
			r.IsPreview = !isExact
			return r, isExact, true
		}
	}
	if ent := m.lookupTinyLocked(canon, modNano, size, gen); ent != nil && ent.res.HasVisual() {
		m.stats.tinyHits++
		r := ent.res
		r.FromCache = true
		r.Loading = false
		// A blurred tiny preview cannot replace even a small original.
		isExact := cardThumbTinySide >= wantSide
		r.IsPreview = !isExact
		return r, isExact, true
	}
	return editor.ImageResource{}, false, false
}

// LookupFallback returns the highest-resolution poster thumbnail currently
// resident in memory for full so full-quality views (detail, picker, lightbox)
// can paint an immediate preview while decoding full resolution.
func (m *cardThumbManager) LookupFallback(full string, modNano, size int64) (editor.ImageResource, bool) {
	res, _, ok := m.LookupBest(full, cardDetailTierMax, modNano, size)
	return res, ok
}

// TouchDetailCard promotes cardKey to MRU in the 12-card recent LRU, associates
// its canonical image paths with the card (deduplicated across cards), promotes
// resident detail entries, and evicts cards beyond the 12-card bound.
func (m *cardThumbManager) TouchDetailCard(cardKey string, fullPaths []string) {
	if m == nil || cardKey == "" {
		return
	}
	canons := make([]string, 0, len(fullPaths))
	for _, full := range fullPaths {
		if c := m.canonKey(full); c != "" {
			canons = append(canons, c)
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.touchDetailCardLocked(cardKey, canons)
	m.evictDetailLocked()
}

// SetVisibleDetailCards records the currently visible detail/picker cards and
// their image files so budget eviction protects active views.
func (m *cardThumbManager) SetVisibleDetailCards(cardKeys []string, fullPaths []string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	clear(m.visibleCards)
	clear(m.visibleImages)
	for _, ck := range cardKeys {
		if ck != "" {
			m.visibleCards[ck] = struct{}{}
		}
	}
	for _, full := range fullPaths {
		if c := m.canonKey(full); c != "" {
			m.visibleImages[c] = struct{}{}
		}
	}
	m.evictDetailLocked()
}

func (m *cardThumbManager) touchDetailCardLocked(cardKey string, canons []string) {
	if cardKey == "" {
		return
	}
	idx := -1
	for i := range m.recentCards {
		if m.recentCards[i].cardKey == cardKey {
			idx = i
			break
		}
	}
	var rc cardDetailRecentCard
	if idx >= 0 {
		rc = m.recentCards[idx]
		m.recentCards = slices.Delete(m.recentCards, idx, idx+1)
	} else {
		rc = cardDetailRecentCard{cardKey: cardKey, images: make(map[string]struct{}, len(canons))}
	}
	for _, c := range canons {
		if c == "" {
			continue
		}
		rc.images[c] = struct{}{}
		if ent, ok := m.detailMem[c]; ok {
			m.promoteDetailLocked(ent)
		}
	}

	m.recentCards = append(m.recentCards, rc)
}

func (m *cardThumbManager) lookupDetailLocked(canon string, wantSide int, modNano, size int64, gen uint64) *cardDetailMemEntry {
	ent := m.lookupDetailAnyLocked(canon, modNano, size, gen)
	if ent == nil {
		return nil
	}
	if ent.maxSide >= wantSide || (ent.res.Width > 0 && ent.res.Height > 0 && max(ent.res.Width, ent.res.Height) <= ent.maxSide) {
		return ent
	}
	return nil
}

func (m *cardThumbManager) lookupDetailAnyLocked(canon string, modNano, size int64, gen uint64) *cardDetailMemEntry {
	ent, ok := m.detailMem[canon]
	if !ok {
		return nil
	}
	if ent.modNano != modNano || ent.size != size || ent.fileGen != gen {
		m.removeDetailLocked(ent)
		return nil
	}
	m.promoteDetailLocked(ent)
	return ent
}

func (m *cardThumbManager) putDetailLocked(canon, cardKey string, maxSide int, modNano, size int64, gen uint64, res editor.ImageResource) {
	if prev, ok := m.detailMem[canon]; ok {
		// Do not downgrade an already-fresh higher-resolution detail entry unless
		// replacing stale metadata or invalidation generation.
		if prev.modNano == modNano && prev.size == size && prev.fileGen == gen && prev.maxSide > maxSide && prev.res.HasVisual() {
			m.promoteDetailLocked(prev)
			if cardKey != "" {
				m.touchDetailCardLocked(cardKey, []string{canon})
			}
			return
		}
		m.removeDetailLocked(prev)
	}
	b := bitmapBytes(res)
	ent := &cardDetailMemEntry{
		canon:   canon,
		maxSide: maxSide,
		modNano: modNano,
		size:    size,
		fileGen: gen,
		bytes:   b,
		res:     res,
	}
	m.detailMem[canon] = ent
	m.detailBytes += b
	m.pushFrontDetailLocked(ent)
	if cardKey != "" {
		m.touchDetailCardLocked(cardKey, []string{canon})
	}
	m.evictDetailLocked()
}

func (m *cardThumbManager) pushFrontDetailLocked(ent *cardDetailMemEntry) {
	ent.prev = nil
	ent.next = m.detailHead
	if m.detailHead != nil {
		m.detailHead.prev = ent
	} else {
		m.detailTail = ent
	}
	m.detailHead = ent
}

func (m *cardThumbManager) promoteDetailLocked(ent *cardDetailMemEntry) {
	if m.detailHead == ent {
		return
	}
	if ent.prev != nil {
		ent.prev.next = ent.next
	}
	if ent.next != nil {
		ent.next.prev = ent.prev
	} else {
		m.detailTail = ent.prev
	}
	m.pushFrontDetailLocked(ent)
}

func (m *cardThumbManager) removeDetailLocked(ent *cardDetailMemEntry) {
	delete(m.detailMem, ent.canon)
	m.detailBytes -= ent.bytes
	if ent.prev != nil {
		ent.prev.next = ent.next
	} else {
		m.detailHead = ent.next
	}
	if ent.next != nil {
		ent.next.prev = ent.prev
	} else {
		m.detailTail = ent.prev
	}
	ent.prev, ent.next = nil, nil
}

func (m *cardThumbManager) isDetailReferencedLocked(canon string) bool {
	if _, vis := m.visibleImages[canon]; vis {
		return true
	}
	for _, rc := range m.recentCards {
		if _, ok := rc.images[canon]; ok {
			return true
		}
	}
	return false
}

func (m *cardThumbManager) evictDetailLocked() {
	// 1. Enforce recent-card LRU depth (12 cards), protecting visible cards.
	for len(m.recentCards) > m.detailMaxCard {
		victim := -1
		for i, rc := range m.recentCards {
			if _, vis := m.visibleCards[rc.cardKey]; !vis {
				victim = i
				break
			}
		}
		if victim < 0 {
			break
		}
		dropped := m.recentCards[victim]
		m.recentCards = slices.Delete(m.recentCards, victim, victim+1)
		for canon := range dropped.images {
			if !m.isDetailReferencedLocked(canon) {
				if ent, ok := m.detailMem[canon]; ok {
					m.removeDetailLocked(ent)
					m.stats.detailEvicts++
				}
			}
		}
	}

	// 2. Enforce total detail byte budget (96 MiB):
	//    (a) First drop unreferenced non-visible entries (LRU tail first).
	for m.detailBytes > m.detailBudget {
		var victim *cardDetailMemEntry
		for cur := m.detailTail; cur != nil; cur = cur.prev {
			if _, vis := m.visibleImages[cur.canon]; vis {
				continue
			}
			if !m.isDetailReferencedLocked(cur.canon) {
				victim = cur
				break
			}
		}
		if victim == nil {
			break
		}
		m.removeDetailLocked(victim)
		m.stats.detailEvicts++
	}

	//    (b) Next evict oldest non-visible recent cards (degrading them to
	//        grid/strip/tiny previews which stay warm in mem/tinyMem).
	for m.detailBytes > m.detailBudget {
		evictedAny := false
		for i := 0; i < len(m.recentCards); i++ {
			rc := m.recentCards[i]
			if _, vis := m.visibleCards[rc.cardKey]; vis {
				continue
			}
			var victim *cardDetailMemEntry
			for cur := m.detailTail; cur != nil; cur = cur.prev {
				if _, vis := m.visibleImages[cur.canon]; vis {
					continue
				}
				if _, belongs := rc.images[cur.canon]; belongs {
					victim = cur
					break
				}
			}
			if victim != nil {
				m.removeDetailLocked(victim)
				m.stats.detailEvicts++
				evictedAny = true
				break
			}
		}
		if !evictedAny {
			break
		}
	}

	//    (c) Finally evict any remaining non-visible detail entry (LRU tail).
	for m.detailBytes > m.detailBudget {
		var victim *cardDetailMemEntry
		for cur := m.detailTail; cur != nil; cur = cur.prev {
			if _, vis := m.visibleImages[cur.canon]; !vis {
				victim = cur
				break
			}
		}
		if victim == nil {
			break
		}
		m.removeDetailLocked(victim)
		m.stats.detailEvicts++
	}
}

func (m *cardThumbManager) lookupTinyLocked(canon string, modNano, size int64, gen uint64) *cardThumbMemEntry {
	ent, ok := m.tinyMem[canon]
	if !ok {
		return nil
	}
	if ent.modNano != modNano || ent.size != size || ent.fileGen != gen {
		m.removeTinyLocked(ent)
		return nil
	}
	m.promoteTinyLocked(ent)
	return ent
}

func (m *cardThumbManager) putTinyLocked(canon string, modNano, size int64, gen uint64, res editor.ImageResource) {
	if !res.HasVisual() {
		return
	}
	if prev, ok := m.tinyMem[canon]; ok {
		m.removeTinyLocked(prev)
	}
	b := bitmapBytes(res)
	ent := &cardThumbMemEntry{
		key:     cardThumbKey{canon, cardThumbTinySide},
		modNano: modNano,
		size:    size,
		fileGen: gen,
		bytes:   b,
		res:     res,
	}
	m.tinyMem[canon] = ent
	m.tinyBytes += b
	m.pushFrontTinyLocked(ent)
	for m.tinyTail != nil && (m.tinyBytes > m.tinyBudget || len(m.tinyMem) > m.tinyMax) {
		m.removeTinyLocked(m.tinyTail)
	}
}

func (m *cardThumbManager) pushFrontTinyLocked(ent *cardThumbMemEntry) {
	ent.prev = nil
	ent.next = m.tinyHead
	if m.tinyHead != nil {
		m.tinyHead.prev = ent
	} else {
		m.tinyTail = ent
	}
	m.tinyHead = ent
}

func (m *cardThumbManager) promoteTinyLocked(ent *cardThumbMemEntry) {
	if m.tinyHead == ent {
		return
	}
	if ent.prev != nil {
		ent.prev.next = ent.next
	}
	if ent.next != nil {
		ent.next.prev = ent.prev
	} else {
		m.tinyTail = ent.prev
	}
	m.pushFrontTinyLocked(ent)
}

func (m *cardThumbManager) removeTinyLocked(ent *cardThumbMemEntry) {
	delete(m.tinyMem, ent.key.canonPath)
	m.tinyBytes -= ent.bytes
	if ent.prev != nil {
		ent.prev.next = ent.next
	} else {
		m.tinyHead = ent.next
	}
	if ent.next != nil {
		ent.next.prev = ent.prev
	} else {
		m.tinyTail = ent.prev
	}
	ent.prev, ent.next = nil, nil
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

// NextHoverGen advances the hover prefetch epoch and cancels obsolete queued
// hover prefetch jobs so moving across cards drops old hover work immediately.
func (m *cardThumbManager) NextHoverGen() uint64 {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	m.hoverGen++
	gen := m.hoverGen
	kept := m.queue[:0]
	for _, job := range m.queue {
		if job.priority == cardThumbPriHover && job.hoverGen < gen {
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
	return gen
}

func (m *cardThumbManager) CurrentHoverGen() uint64 {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	gen := m.hoverGen
	m.mu.Unlock()
	return gen
}

// CancelStale cancels queued prefetch/viewport/hover jobs older than
// minViewportGen and any queued jobs whose isStale predicate reports true.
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
		bgStale := (job.priority == cardThumbPriPrefetch || job.priority == cardThumbPriViewport) && job.viewportGen < minViewportGen
		drop := job.cancelled || cancelAllQueued || bgStale ||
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

// cancelUnusedDetail removes only queued work. A running decode can still
// warm the cache, and its result cannot replace a newer request.
func (m *cardThumbManager) cancelUnusedDetail(cardKey string, keep map[string]bool) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var removed []string
	m.queue = slices.DeleteFunc(m.queue, func(job *cardThumbJob) bool {
		if job.cardKey != cardKey || !isDetailTier(job.key.maxSide) || keep[job.full] {
			return false
		}
		job.cancel()
		if m.inflight[job.key] == job {
			delete(m.inflight, job.key)
		}
		removed = append(removed, job.full)
		m.stats.cancelled++
		return true
	})
	return removed
}

// InvalidateFile drops all cached thumbnails (memory across all tiers and disk)
// for full, cancels queued jobs, and advances full's generation so any
// in-flight decode is dropped before committing stale data.
func (m *cardThumbManager) InvalidateFile(full string) {
	if m == nil || full == "" {
		return
	}
	canon := m.canonKey(full)
	m.mu.Lock()
	m.fileGen[canon]++
	if ent, ok := m.detailMem[canon]; ok {
		m.removeDetailLocked(ent)
	}
	if ent, ok := m.tinyMem[canon]; ok {
		m.removeTinyLocked(ent)
	}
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
	for canon, ent := range m.detailMem {
		if matches(canon) {
			side := ent.maxSide
			m.removeDetailLocked(ent)
			m.fileGen[canon]++
			if diskDir != "" {
				diskToRemove = append(diskToRemove, cardThumbDiskPath(diskDir, canon, side))
			}
		}
	}
	for canon, ent := range m.tinyMem {
		if matches(canon) {
			m.removeTinyLocked(ent)
			m.fileGen[canon]++
			if diskDir != "" {
				diskToRemove = append(diskToRemove, cardThumbDiskPath(diskDir, canon, cardThumbTinySide))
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
		m.recentCards = nil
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
	m.pending = nil
	m.pendingBody = nil
	m.pendingHover = nil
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

// DecodeSync decodes (or loads from memory/disk cache) a poster or detail
// preview synchronously without spawning worker goroutines.
func (m *cardThumbManager) DecodeSync(full string, local bool, maxSide int, modNano, size int64) editor.ImageResource {
	return m.DecodeSyncCard(full, "", local, maxSide, modNano, size)
}

func (m *cardThumbManager) DecodeSyncCard(full, cardKey string, local bool, maxSide int, modNano, size int64) editor.ImageResource {
	if m == nil {
		return decodeLocalImageThumbScaled(full, local, maxSide)
	}
	if res, ok := m.Lookup(full, maxSide, modNano, size); ok {
		if cardKey != "" && isDetailTier(maxSide) {
			m.TouchDetailCard(cardKey, []string{full})
		}
		return res
	}
	canon := m.canonKey(full)
	m.mu.Lock()
	gen := m.fileGenLocked(canon)
	diskDir := m.diskDir
	m.mu.Unlock()

	res, tinyRes, diskHit := m.loadOrDecodeThumb(canon, full, local, maxSide, modNano, size, gen, diskDir)
	m.mu.Lock()
	if diskHit {
		m.stats.diskHits++
	} else if res.HasVisual() {
		m.stats.decodes++
	}
	if m.fileGenLocked(canon) == gen {
		if tinyRes.HasVisual() {
			m.putTinyLocked(canon, modNano, size, gen, tinyRes)
		}
		m.storeDecodedLocked(cardThumbKey{canon, maxSide}, cardKey, modNano, size, gen, res)
	}
	m.mu.Unlock()
	return res
}

func (m *cardThumbManager) storeDecodedLocked(key cardThumbKey, cardKey string, modNano, size int64, gen uint64, res editor.ImageResource) {
	switch {
	case isDetailTier(key.maxSide):
		if res.HasVisual() {
			m.putDetailLocked(key.canonPath, cardKey, key.maxSide, modNano, size, gen, res)
		}
	case isTinyTier(key.maxSide):
		if res.HasVisual() {
			m.putTinyLocked(key.canonPath, modNano, size, gen, res)
		}
	default:
		// Keep failed strip decodes in the bounded cache too. Otherwise the
		// completion repaint schedules the same broken image indefinitely.
		if res.HasVisual() || key.maxSide == cardThumbStripSide {
			m.putMemLocked(key, modNano, size, gen, res)
		}
	}
}

// Enqueue schedules an asynchronous poster or detail preview decode with
// duplicate coalescing, priority scheduling (Visible > Strip > Hover >
// Viewport > Prefetch), and bounded queueing. Returns true if a job was
// queued or coalesced.
func (m *cardThumbManager) Enqueue(req cardThumbRequest) bool {
	if m == nil || req.full == "" || req.maxSide <= 0 {
		return false
	}
	// Background work may populate the image cache, but it must never
	// promote a card ahead of one the user actually opened.
	if req.priority <= cardThumbPriHover {
		req.cardKey = ""
	}
	canon := m.canonKey(req.full)
	key := cardThumbKey{canon, req.maxSide}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return false
	}
	if (req.priority == cardThumbPriPrefetch || req.priority == cardThumbPriViewport) && req.viewportGen < m.viewportGen {
		m.mu.Unlock()
		return false
	}
	if req.priority == cardThumbPriHover && req.hoverGen < m.hoverGen {
		m.mu.Unlock()
		return false
	}
	gen := m.fileGenLocked(canon)
	// Fast-path: check memory again under the same lock.
	if res, hit := m.lookupForEnqueueLocked(key, req.cardKey, req.modNano, req.size, gen); hit {
		m.mu.Unlock()
		if req.onDone != nil {
			req.onDone(res)
		}
		return true
	}

	if existing, ok := m.inflight[key]; ok && !existing.cancelled {
		if existing.modNano == req.modNano && existing.size == req.size && existing.fileGen == gen {
			if req.priority > existing.priority {
				existing.priority = req.priority
			}
			if req.viewportGen > existing.viewportGen {
				existing.viewportGen = req.viewportGen
			}
			if req.hoverGen > existing.hoverGen {
				existing.hoverGen = req.hoverGen
			}
			if existing.cardKey == "" && req.cardKey != "" {
				existing.cardKey = req.cardKey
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

	// Enforce background prefetch queue bound so idle/hover work never starves
	// foreground visible requests.
	if req.priority <= cardThumbPriHover {
		prefetchCount := 0
		for _, qj := range m.queue {
			if qj.priority <= cardThumbPriHover {
				prefetchCount++
			}
		}
		for prefetchCount >= cardThumbMaxQueuedPrefetch {
			if !m.dropLowestLocked(req.priority) {
				m.mu.Unlock()
				return false
			}
			prefetchCount--
		}
	}
	for len(m.queue) >= cardThumbMaxQueuedTotal {
		if !m.dropLowestLocked(cardThumbPriHover) {
			// Visible jobs already own placeholders. Retry on the next paint.
			m.mu.Unlock()
			return false
		}
	}

	m.jobSeq++
	job := &cardThumbJob{
		key:         key,
		full:        req.full,
		cardKey:     req.cardKey,
		local:       req.local,
		modNano:     req.modNano,
		size:        req.size,
		fileGen:     gen,
		priority:    req.priority,
		viewportGen: req.viewportGen,
		hoverGen:    req.hoverGen,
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

func (m *cardThumbManager) lookupForEnqueueLocked(key cardThumbKey, cardKey string, modNano, size int64, gen uint64) (editor.ImageResource, bool) {
	if isDetailTier(key.maxSide) {
		if ent := m.lookupDetailLocked(key.canonPath, key.maxSide, modNano, size, gen); ent != nil {
			m.stats.detailHits++
			if cardKey != "" {
				m.touchDetailCardLocked(cardKey, []string{key.canonPath})
			}
			res := ent.res
			res.FromCache = true
			res.IsPreview = false
			return res, true
		}
		return editor.ImageResource{}, false
	}
	if isTinyTier(key.maxSide) {
		if ent := m.lookupTinyLocked(key.canonPath, modNano, size, gen); ent != nil {
			m.stats.tinyHits++
			res := ent.res
			res.FromCache = true
			return res, true
		}
		return editor.ImageResource{}, false
	}
	if ent := m.lookupLocked(key, modNano, size, gen); ent != nil {
		m.stats.memHits++
		res := ent.res
		res.FromCache = true
		return res, true
	}
	if key.maxSide < cardThumbGridSide {
		if ent := m.lookupLocked(cardThumbKey{key.canonPath, cardThumbGridSide}, modNano, size, gen); ent != nil {
			m.stats.memHits++
			res := ent.res
			res.FromCache = true
			return res, true
		}
	}
	if ent := m.lookupDetailAnyLocked(key.canonPath, modNano, size, gen); ent != nil && ent.res.HasVisual() {
		m.stats.detailHits++
		res := ent.res
		res.FromCache = true
		return res, true
	}
	return editor.ImageResource{}, false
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
			((job.priority == cardThumbPriPrefetch || job.priority == cardThumbPriViewport) && job.viewportGen < m.viewportGen) ||
			(job.priority == cardThumbPriHover && job.hoverGen < m.hoverGen) ||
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

		res, tinyRes, diskHit := m.loadOrDecodeThumb(job.key.canonPath, job.full, job.local, job.key.maxSide, job.modNano, job.size, job.fileGen, diskDir)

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
		if tinyRes.HasVisual() {
			m.putTinyLocked(job.key.canonPath, job.modNano, job.size, job.fileGen, tinyRes)
		}
		// Visits are recorded on request, not when slow decodes happen to finish.
		m.storeDecodedLocked(job.key, "", job.modNano, job.size, job.fileGen, res)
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

func (m *cardThumbManager) loadOrDecodeThumb(canon, full string, local bool, maxSide int, modNano, size int64, gen uint64, diskDir string) (editor.ImageResource, editor.ImageResource, bool) {
	if diskDir != "" {
		if res, ok := readDiskCardThumb(diskDir, canon, full, local, maxSide, modNano, size); ok {
			return res, editor.ImageResource{}, true
		}
	}
	res, tinyRes, payload, srcDigest := m.decodeCardThumbWithGuard(full, local, maxSide, size, diskDir != "")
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
	return res, tinyRes, false
}

func (m *cardThumbManager) decodeCardThumbWithGuard(full string, local bool, maxSide int, size int64, wantPayload bool) (editor.ImageResource, editor.ImageResource, []byte, [sha256.Size]byte) {
	// Serialize huge source decodes so concurrent 30-55MP photos never spike RAM
	// or starve smaller foreground decodes.
	huge := size > cardThumbHugeFileBytes
	if huge && m != nil && m.hugeDecodeSem != nil {
		m.hugeDecodeSem <- struct{}{}
		defer func() { <-m.hugeDecodeSem }()
	}
	return decodeCardThumbAndPayload(full, local, maxSide, wantPayload, !huge && m != nil && m.hugeDecodeSem != nil, m.hugeDecodeSem)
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
	res, _, _, _ := decodeCardThumbAndPayload(full, local, maxSide, false, false, nil)
	return res
}

func decodeCardThumbAndPayload(full string, local bool, maxSide int, wantPayload, acquireHugeByPixels bool, hugeSem chan struct{}) (editor.ImageResource, editor.ImageResource, []byte, [sha256.Size]byte) {
	var zero [sha256.Size]byte
	data, problem, ok := readRegularImageFile(full, maxLocalImageBytes)
	if !ok {
		return editor.ImageResource{Problem: problem, Local: local}, editor.ImageResource{}, nil, zero
	}
	digest := cardThumbBytesFingerprint(data)

	if looksLikeSVG(data) {
		if svg, err := ui.ParseSVG(data); err == nil {
			adaptive := bytes.Contains(data, []byte("prefers-color-scheme")) || bytes.Contains(data, []byte("currentColor"))
			return editor.RasterizeSVGResource(svg, local, adaptive), editor.ImageResource{}, nil, digest
		}
		return editor.ImageResource{Problem: editor.ImageUnsupported, Local: local}, editor.ImageResource{}, nil, digest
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
	origPixels := int64(origW) * int64(origH)
	if acquireHugeByPixels && hugeSem != nil && origPixels > cardThumbHugePixels {
		hugeSem <- struct{}{}
		defer func() { <-hugeSem }()
	}

	// A Bitmap does not expose its pixels. Decode once to an image so the
	// display bitmap, tiny preview and disk poster can share a source. In
	// particular DecodeBitmapScaled on JPEG would otherwise expand the source
	// into full-size RGBA for each requested size.
	smallEnough := origW > 0 && origH > 0 && origW <= maxSide && origH <= maxSide && len(data) <= 128<<10 && orient <= 1 && !isAnim
	if origPixels > imagecodec.MaxAnimationCanvasPixels {
		return editor.ImageResource{Problem: editor.ImageUnreadable, Local: local}, editor.ImageResource{}, nil, digest
	}
	img, _, decErr := imagecodec.Decode(bytes.NewReader(data))
	if decErr != nil {
		bmp, err := editor.DecodeThumbnail(data, maxSide)
		if err != nil {
			return editor.ImageResource{Problem: editor.ImageUnsupported, Local: local}, editor.ImageResource{}, nil, digest
		}
		if origW <= 0 || origH <= 0 {
			origW, origH = bmp.Size()
		}
		return editor.ImageResource{Bitmap: bmp, Width: origW, Height: origH, Local: local}, editor.ImageResource{}, nil, digest
	}
	// Downsample large photos directly from the decoder's YCbCr planes.
	// Apply EXIF transforms only to the reduced image.
	if b := img.Bounds(); origPixels > cardThumbMaxFullRGBAPix && maxSide > 0 && max(b.Dx(), b.Dy()) > maxSide {
		side := max(b.Dx(), b.Dy())
		scaled := image.NewRGBA(image.Rect(0, 0, max(1, b.Dx()*maxSide/side), max(1, b.Dy()*maxSide/side)))
		xdraw.ApproxBiLinear.Scale(scaled, scaled.Bounds(), img, b, xdraw.Src, nil)
		img = scaled
	}
	img = applyEXIFOrientation(img, orient)
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return editor.ImageResource{Problem: editor.ImageUnsupported, Local: local}, editor.ImageResource{}, nil, digest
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
	var tinyRes editor.ImageResource
	if isTinyTier(maxSide) {
		rgba = boxBlurRGBA(rgba, 2)
	} else {
		tw, th := dw, dh
		if side := max(dw, dh); side > cardThumbTinySide {
			tw = max(1, int(int64(dw)*int64(cardThumbTinySide)/int64(side)))
			th = max(1, int(int64(dh)*int64(cardThumbTinySide)/int64(side)))
		}
		tinyRGBA := boxBlurRGBA(editor.ShrinkRGBA(rgba, tw, th), 2)
		tinyRes = editor.ImageResource{Bitmap: ui.NewBitmap(tinyRGBA), Width: origW, Height: origH, Local: local}
	}
	if !wantPayload || smallEnough && !isTinyTier(maxSide) {
		var payload []byte
		if wantPayload {
			payload = data
		}
		return editor.ImageResource{Bitmap: ui.NewBitmap(rgba), Width: origW, Height: origH, Local: local}, tinyRes, payload, digest
	}
	var payloadBuf bytes.Buffer
	var encErr error
	if isDetailTier(maxSide) && rgbaOpaque(rgba) {
		encErr = jpeg.Encode(&payloadBuf, rgba, &jpeg.Options{Quality: 88})
	} else {
		enc := png.Encoder{CompressionLevel: png.BestSpeed}
		encErr = enc.Encode(&payloadBuf, rgba)
	}
	if encErr != nil {
		return editor.ImageResource{Bitmap: ui.NewBitmap(rgba), Width: origW, Height: origH, Local: local}, tinyRes, nil, digest
	}
	return editor.ImageResource{Bitmap: ui.NewBitmap(rgba), Width: origW, Height: origH, Local: local}, tinyRes, payloadBuf.Bytes(), digest
}

func rgbaOpaque(img *image.RGBA) bool {
	if img == nil {
		return false
	}
	pix := img.Pix
	for i := 3; i < len(pix); i += 4 {
		if pix[i] != 0xff {
			return false
		}
	}
	return true
}

// boxBlurRGBA applies a cheap 2-pass separable box blur on small preview
// buffers (<= 64px) in pure Go so cold tiny previews look smooth and soft.
func boxBlurRGBA(src *image.RGBA, radius int) *image.RGBA {
	if src == nil || radius <= 0 {
		return src
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if w <= 2 || h <= 2 {
		return src
	}
	tmp := image.NewRGBA(image.Rect(0, 0, w, h))
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	cur, nxt := src, tmp
	for pass := 0; pass < 2; pass++ {
		if pass == 1 {
			cur, nxt = dst, tmp
		}
		// Horizontal pass: cur -> nxt.
		for y := 0; y < h; y++ {
			sRow := cur.Pix[y*cur.Stride:]
			dRow := nxt.Pix[y*nxt.Stride:]
			for x := 0; x < w; x++ {
				var sr, sg, sb, sa, cnt int
				x0, x1 := max(0, x-radius), min(w-1, x+radius)
				for xx := x0; xx <= x1; xx++ {
					off := xx * 4
					sr += int(sRow[off])
					sg += int(sRow[off+1])
					sb += int(sRow[off+2])
					sa += int(sRow[off+3])
					cnt++
				}
				off := x * 4
				dRow[off] = uint8(sr / cnt)
				dRow[off+1] = uint8(sg / cnt)
				dRow[off+2] = uint8(sb / cnt)
				dRow[off+3] = uint8(sa / cnt)
			}
		}
		// Vertical pass: nxt -> dst.
		for y := 0; y < h; y++ {
			dRow := dst.Pix[y*dst.Stride:]
			y0, y1 := max(0, y-radius), min(h-1, y+radius)
			cnt := y1 - y0 + 1
			for x := 0; x < w; x++ {
				var sr, sg, sb, sa int
				off := x * 4
				for yy := y0; yy <= y1; yy++ {
					sRow := nxt.Pix[yy*nxt.Stride:]
					sr += int(sRow[off])
					sg += int(sRow[off+1])
					sb += int(sRow[off+2])
					sa += int(sRow[off+3])
				}
				dRow[off] = uint8(sr / cnt)
				dRow[off+1] = uint8(sg / cnt)
				dRow[off+2] = uint8(sb / cnt)
				dRow[off+3] = uint8(sa / cnt)
			}
		}
	}
	return dst
}
