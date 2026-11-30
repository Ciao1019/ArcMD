package search

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"
)

const (
	cacheMagic          = "ARCMSCH\x01"
	cacheVersion uint32 = 1
)

var errInvalidCache = errors.New("search: invalid or incompatible disk cache")

// SaveCache atomically writes the pure disk index snapshot to path with 0600
// permissions so private document text stays unreadable to other local users.
// Live unsaved overlays must never be passed to SaveCache.
func SaveCache(path string, ix *Index) error {
	if path == "" {
		return nil
	}
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return errors.New("search: cache target is not a regular file")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	w := bufio.NewWriterSize(f, 256<<10)
	var scratch [8]byte
	writeU32 := func(v uint32) error {
		binary.LittleEndian.PutUint32(scratch[:4], v)
		_, err := w.Write(scratch[:4])
		return err
	}
	writeU64 := func(v uint64) error {
		binary.LittleEndian.PutUint64(scratch[:], v)
		_, err := w.Write(scratch[:])
		return err
	}
	writeStr := func(s string) error {
		if uint64(len(s)) > uint64(^uint32(0)) {
			return errors.New("search: cache string too large")
		}
		if err := writeU32(uint32(len(s))); err != nil {
			return err
		}
		_, err := w.WriteString(s)
		return err
	}
	fail := func(err error) error {
		_ = f.Close()
		return err
	}
	if _, err := w.WriteString(cacheMagic); err != nil {
		return fail(err)
	}
	if err := writeU32(cacheVersion); err != nil {
		return fail(err)
	}
	var count uint32
	if ix != nil {
		count = uint32(len(ix.order))
	}
	if err := writeU32(count); err != nil {
		return fail(err)
	}
	if ix != nil {
		for _, k := range ix.order {
			e := ix.entries[k]
			if e == nil {
				for range 5 {
					if err := writeStr(""); err != nil {
						return fail(err)
					}
				}
				if err := writeU64(0); err != nil {
					return fail(err)
				}
				if err := writeU64(0); err != nil {
					return fail(err)
				}
				if err := writeU32(0); err != nil {
					return fail(err)
				}
				continue
			}
			for _, s := range []string{e.space, e.path, e.file, e.icon, e.text} {
				if err := writeStr(s); err != nil {
					return fail(err)
				}
			}
			if err := writeU64(uint64(e.size)); err != nil {
				return fail(err)
			}
			if err := writeU64(uint64(e.mod.Unix())); err != nil {
				return fail(err)
			}
			if err := writeU32(uint32(e.mod.Nanosecond())); err != nil {
				return fail(err)
			}
		}
	}
	if err := w.Flush(); err != nil {
		return fail(err)
	}
	if err := f.Sync(); err != nil {
		return fail(err)
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// LoadCache reads a previously saved disk index snapshot. Corrupt, symlinked,
// missing, or incompatible caches return an error so callers rebuild safely.
func LoadCache(path string) (*Index, error) {
	if path == "" {
		return nil, errInvalidCache
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errInvalidCache
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 256<<10)
	read := int64(0)
	size := info.Size()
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
	headerLen := len(cacheMagic) + 8
	if size < int64(headerLen) {
		return nil, errInvalidCache
	}
	var fixedBuf [20]byte
	head := fixedBuf[:headerLen]
	if !readInto(head) || string(head[:len(cacheMagic)]) != cacheMagic {
		return nil, errInvalidCache
	}
	ver := binary.LittleEndian.Uint32(head[len(cacheMagic):])
	if ver != cacheVersion {
		return nil, errInvalidCache
	}
	count := binary.LittleEndian.Uint32(head[len(cacheMagic)+4:])
	// Each entry takes at least 5*4 + 20 = 40 bytes.
	if uint64(count)*40 > uint64(size-read) {
		return nil, errInvalidCache
	}

	const maxReuseBuf = 256 << 10
	var strBuf []byte
	readStr := func() (string, bool) {
		if !readInto(fixedBuf[:4]) {
			return "", false
		}
		n := int(binary.LittleEndian.Uint32(fixedBuf[:4]))
		if n < 0 || int64(n) > size-read {
			return "", false
		}
		if n == 0 {
			return "", true
		}
		var dst []byte
		if n <= maxReuseBuf {
			if cap(strBuf) < n {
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

	ix := &Index{
		entries: make(map[key]*entry, count),
		order:   make([]key, 0, count),
	}
	for i := uint32(0); i < count; i++ {
		space, ok1 := readStr()
		relPath, ok2 := readStr()
		file, ok3 := readStr()
		icon, ok4 := readStr()
		text, ok5 := readStr()
		ok := readInto(fixedBuf[:20])
		if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok {
			return nil, errInvalidCache
		}
		entrySize := int64(binary.LittleEndian.Uint64(fixedBuf[:8]))
		modSec := int64(binary.LittleEndian.Uint64(fixedBuf[8:16]))
		modNsec := int32(binary.LittleEndian.Uint32(fixedBuf[16:20]))
		if space == "" || relPath == "" {
			continue
		}
		k := key{space, relPath}
		if _, dup := ix.entries[k]; dup {
			continue
		}
		ix.entries[k] = &entry{
			file:  file,
			text:  text,
			icon:  icon,
			size:  entrySize,
			mod:   time.Unix(modSec, int64(modNsec)),
			space: space,
			path:  relPath,
		}
		ix.order = append(ix.order, k)
	}
	if read != size {
		return nil, errInvalidCache
	}
	return ix, nil
}
