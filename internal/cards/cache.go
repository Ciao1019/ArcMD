package cards

import (
	"bufio"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	cardCacheMagic          = "ARCMCRD\x01"
	cardCacheVersion uint32 = 2
	cardCacheHeadLen        = len(cardCacheMagic) + 4 + 4 // magic(8) + ver(4) + count(4)
)

var (
	errInvalidCardCache = errors.New("cards: invalid or incompatible disk cache")
	cardCacheLocks      sync.Map // clean path -> *sync.RWMutex
)

func cardCacheLockFor(p string) *sync.RWMutex {
	clean := filepath.Clean(p)
	if v, ok := cardCacheLocks.Load(clean); ok {
		return v.(*sync.RWMutex)
	}
	mu := &sync.RWMutex{}
	actual, _ := cardCacheLocks.LoadOrStore(clean, mu)
	return actual.(*sync.RWMutex)
}

// SaveCache atomically persists ix to path with 0600 permissions so private
// card content stays unreadable to other local users.
func SaveCache(path string, ix *Index) error {
	if path == "" {
		return nil
	}
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return errors.New("cards: cache target is not a regular file")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmpPath := f.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = f.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	checksum := crc32.NewIEEE()
	bw := bufio.NewWriterSize(io.MultiWriter(f, checksum), 128<<10)
	var scratch [8]byte
	writeU32 := func(v uint32) error {
		binary.LittleEndian.PutUint32(scratch[:4], v)
		_, err := bw.Write(scratch[:4])
		return err
	}
	writeU64 := func(v uint64) error {
		binary.LittleEndian.PutUint64(scratch[:], v)
		_, err := bw.Write(scratch[:])
		return err
	}
	writeStr := func(s string) error {
		if uint64(len(s)) > uint64(^uint32(0)) {
			return errors.New("cards: cache string too large")
		}
		if err := writeU32(uint32(len(s))); err != nil {
			return err
		}
		_, err := bw.WriteString(s)
		return err
	}
	writeStrSlice := func(items []string) error {
		if uint64(len(items)) > uint64(^uint32(0)) {
			return errors.New("cards: cache slice too large")
		}
		if err := writeU32(uint32(len(items))); err != nil {
			return err
		}
		for _, s := range items {
			if err := writeStr(s); err != nil {
				return err
			}
		}
		return nil
	}

	var entries []cachedFile
	if ix != nil && len(ix.files) > 0 {
		entries = make([]cachedFile, 0, len(ix.files))
		for _, c := range ix.cards {
			if cf, ok := ix.files[c.SpaceID+"\x00"+c.RelPath]; ok {
				entries = append(entries, cf)
			}
		}
	}

	if _, err := bw.WriteString(cardCacheMagic); err != nil {
		return err
	}
	if err := writeU32(cardCacheVersion); err != nil {
		return err
	}
	if err := writeU32(uint32(len(entries))); err != nil {
		return err
	}

	for _, cf := range entries {
		c := cf.card
		for _, s := range []string{
			c.SpaceID, c.SpaceName, cf.root, c.RelPath,
			c.ID, c.Kind, c.Title,
			c.Source.Kind, c.Source.SpaceID, c.Source.Path, c.Source.URL, c.Source.Locator, c.Source.Label,
			c.Body, c.Excerpt, c.Cover, c.CoverImage, c.CoverFit, c.ExtraYAML, c.ParseError,
		} {
			if err := writeStr(s); err != nil {
				return err
			}
		}
		if err := writeStrSlice(c.Tags); err != nil {
			return err
		}
		if err := writeU64(uint64(cf.size)); err != nil {
			return err
		}
		if err := writeU64(uint64(cf.modTime.Unix())); err != nil {
			return err
		}
		if err := writeU32(uint32(cf.modTime.Nanosecond())); err != nil {
			return err
		}
		var createdSec int64
		var createdNsec int32
		if !c.Created.IsZero() {
			createdSec = c.Created.Unix()
			createdNsec = int32(c.Created.Nanosecond())
		}
		if err := writeU64(uint64(createdSec)); err != nil {
			return err
		}
		if err := writeU32(uint32(createdNsec)); err != nil {
			return err
		}
		if err := writeU32(uint32(max(0, c.ImageCount))); err != nil {
			return err
		}
		if err := writeU64(math.Float64bits(c.CoverX)); err != nil {
			return err
		}
		if err := writeU64(math.Float64bits(c.CoverY)); err != nil {
			return err
		}
		if _, err := bw.Write(c.digest[:]); err != nil {
			return err
		}
	}

	if err := bw.Flush(); err != nil {
		return err
	}
	if err := binary.Write(f, binary.LittleEndian, checksum.Sum32()); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		_ = os.Remove(tmpPath)
		cleanup = false
		return err
	}
	mu := cardCacheLockFor(path)
	mu.Lock()
	err = os.Rename(tmpPath, path)
	mu.Unlock()
	if err != nil {
		_ = os.Remove(tmpPath)
		cleanup = false
		return err
	}
	cleanup = false
	return nil
}

// LoadCache reads a previously saved card index warm snapshot, filtering to
// spaces currently present in spaces whose roots match. Corrupt, symlinked,
// missing, or incompatible caches return an error so callers rebuild safely.
func LoadCache(path string, spaces []SpaceRef) (*Index, error) {
	if path == "" {
		return nil, errInvalidCardCache
	}
	mu := cardCacheLockFor(path)
	mu.RLock()
	defer mu.RUnlock()

	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() < int64(cardCacheHeadLen+4) {
		return nil, errInvalidCardCache
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	size := info.Size() - 4
	read := int64(0)
	checksum := crc32.NewIEEE()
	r := bufio.NewReaderSize(io.TeeReader(io.LimitReader(f, size), checksum), 128<<10)
	readInto := func(dst []byte) bool {
		if int64(len(dst)) > size-read {
			return false
		}
		if _, err := io.ReadFull(r, dst); err != nil {
			return false
		}
		read += int64(len(dst))
		return true
	}

	var head [cardCacheHeadLen]byte
	if !readInto(head[:]) || string(head[:len(cardCacheMagic)]) != cardCacheMagic {
		return nil, errInvalidCardCache
	}
	if binary.LittleEndian.Uint32(head[len(cardCacheMagic):]) != cardCacheVersion {
		return nil, errInvalidCardCache
	}
	count := binary.LittleEndian.Uint32(head[len(cardCacheMagic)+4:])
	const minRec = 20*4 + 4 + 8 + 8 + 4 + 8 + 4 + 4 + 8 + 8 + sha256.Size
	if uint64(count)*minRec > uint64(size-read) {
		return nil, errInvalidCardCache
	}

	var buf8 [8]byte
	var strBuf []byte
	const maxReuseBuf = 256 << 10
	readU32 := func() (uint32, bool) {
		if !readInto(buf8[:4]) {
			return 0, false
		}
		return binary.LittleEndian.Uint32(buf8[:4]), true
	}
	readU64 := func() (uint64, bool) {
		if !readInto(buf8[:]) {
			return 0, false
		}
		return binary.LittleEndian.Uint64(buf8[:]), true
	}
	readStr := func() (string, bool) {
		n, ok := readU32()
		if !ok || int64(n) > size-read {
			return "", false
		}
		if n == 0 {
			return "", true
		}
		var dst []byte
		if int(n) <= maxReuseBuf {
			if cap(strBuf) < int(n) {
				strBuf = make([]byte, n)
			}
			dst = strBuf[:n]
		} else {
			dst = make([]byte, n)
		}
		if !readInto(dst) {
			return "", false
		}
		return string(dst), true
	}
	readStrSlice := func() ([]string, bool) {
		n, ok := readU32()
		if !ok {
			return nil, false
		}
		if n == 0 {
			return nil, true
		}
		if uint64(n)*4 > uint64(size-read) {
			return nil, false
		}
		out := make([]string, n)
		for i := range out {
			s, ok := readStr()
			if !ok {
				return nil, false
			}
			out[i] = s
		}
		return out, true
	}

	spaceByID := make(map[string]SpaceRef, len(spaces))
	for _, sp := range spaces {
		if sp.ID != "" && sp.Root != "" {
			spaceByID[sp.ID] = sp
		}
	}

	files := make(map[string]cachedFile, count)
	all := make([]Card, 0, count)

	for range count {
		var strs [20]string
		for i := range strs {
			s, ok := readStr()
			if !ok {
				return nil, errInvalidCardCache
			}
			strs[i] = s
		}
		tags, ok := readStrSlice()
		if !ok {
			return nil, errInvalidCardCache
		}
		fSize, ok1 := readU64()
		modSec, ok2 := readU64()
		modNsec, ok3 := readU32()
		createdSec, ok4 := readU64()
		createdNsec, ok5 := readU32()
		imgCount, ok6 := readU32()
		cxBits, ok7 := readU64()
		cyBits, ok8 := readU64()
		var digest [sha256.Size]byte
		ok9 := readInto(digest[:])
		if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 || !ok7 || !ok8 || !ok9 {
			return nil, errInvalidCardCache
		}

		spaceID, root, rel := strs[0], strs[2], strs[3]
		sp, active := spaceByID[spaceID]
		if !active || sp.Root != root || !IsCardPath(rel) {
			continue
		}
		modTime := time.Unix(int64(modSec), int64(modNsec))
		var created time.Time
		if createdSec != 0 || createdNsec != 0 {
			created = time.Unix(int64(createdSec), int64(createdNsec))
		}
		c := Card{
			SpaceID:   spaceID,
			SpaceName: sp.Name,
			RelPath:   rel,
			ID:        strs[4],
			Kind:      strs[5],
			Title:     strs[6],
			Source: Source{
				Kind:    strs[7],
				SpaceID: strs[8],
				Path:    strs[9],
				URL:     strs[10],
				Locator: strs[11],
				Label:   strs[12],
			},
			Body:       strs[13],
			Excerpt:    strs[14],
			Cover:      strs[15],
			CoverImage: strs[16],
			CoverFit:   NormalizeCoverFit(strs[17]),
			ExtraYAML:  strs[18],
			ParseError: strs[19],
			Tags:       tags,
			Created:    created,
			Modified:   modTime,
			ImageCount: int(imgCount),
			CoverX:     ClampCoverOffset(math.Float64frombits(cxBits)),
			CoverY:     ClampCoverOffset(math.Float64frombits(cyBits)),
			digest:     digest,
		}
		key := spaceID + "\x00" + rel
		if _, dup := files[key]; dup {
			continue
		}
		files[key] = cachedFile{
			root:    root,
			modTime: modTime,
			size:    int64(fSize),
			card:    c,
		}
		all = append(all, c)
	}
	var stored uint32
	if read != size || binary.Read(f, binary.LittleEndian, &stored) != nil || stored != checksum.Sum32() {
		return nil, errInvalidCardCache
	}
	sortCardsNewestFirst(all)
	return &Index{files: files, cards: all}, nil
}
