package space

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// ExternalID identifies the single built-in collection of opened files.
const ExternalID = "external"

// ErrBuiltIn prevents removing the built-in space, even when it is empty.
var ErrBuiltIn = errors.New("space: built-in spaces cannot be removed")

// IsExternal reports whether this is the built-in collection, not a folder.
func (s *Space) IsExternal() bool { return s != nil && s.ID == ExternalID }

// EnsureExternal creates the collection on first use and keeps it thereafter.
// root is a private metadata directory; it never contains the user's files.
func (st *State) EnsureExternal(name, root string) *Space {
	if s := st.Get(ExternalID); s != nil {
		return s
	}
	s := &Space{ID: ExternalID, Name: name, Root: root, Symbol: "file", ExternalFiles: map[string]string{}}
	s.SetTheme(NewTheme(0))
	st.Spaces = append(st.Spaces, s)
	return s
}

// AddExternal registers an absolute file without scanning or moving anything.
// Local names stay flat and unambiguous even when two folders contain README.md.
func (s *Space) AddExternal(full string) string {
	if !s.IsExternal() || !filepath.IsAbs(full) {
		return ""
	}
	full = filepath.Clean(full)
	for rel, file := range s.ExternalFiles {
		if file == full {
			return rel
		}
	}
	if s.ExternalFiles == nil {
		s.ExternalFiles = map[string]string{}
	}
	base := filepath.Base(full)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for n := 1; ; n++ {
		rel := base
		if n > 1 {
			rel = fmt.Sprintf("%s %d%s", stem, n, ext)
		}
		if _, exists := s.ExternalFiles[rel]; exists {
			continue
		}
		if _, isDir := s.ExternalDirs[rel]; isDir {
			continue
		}
		s.ExternalFiles[rel] = full
		return rel
	}
}

// AddExternalDir registers dir as a folder imported into the built-in external
// space and returns its unique top-level name. An already imported folder
// returns its existing name. It returns "" for a non-external space, a
// relative path, or a filesystem root without a usable name.
func (s *Space) AddExternalDir(dir string) string {
	if !s.IsExternal() || !filepath.IsAbs(dir) {
		return ""
	}
	dir = filepath.Clean(dir)
	for name, existing := range s.ExternalDirs {
		if filepath.Clean(existing) == dir {
			return name
		}
	}
	if filepath.Dir(dir) == dir {
		return ""
	}
	base := filepath.Base(dir)
	if base == "" || base == "." || base == string(filepath.Separator) {
		return ""
	}
	if s.ExternalDirs == nil {
		s.ExternalDirs = map[string]string{}
	}
	taken := func(name string) bool {
		if _, ok := s.ExternalDirs[name]; ok {
			return true
		}
		if _, ok := s.ExternalFiles[name]; ok {
			return true
		}
		prefix := name + "/"
		for rel := range s.ExternalFiles {
			if strings.HasPrefix(rel, prefix) {
				return true
			}
		}
		return false
	}
	for n := 1; ; n++ {
		name := base
		if n > 1 {
			name = fmt.Sprintf("%s %d", base, n)
		}
		if !taken(name) {
			s.ExternalDirs[name] = dir
			return name
		}
	}
}

// ExternalDirOf reports whether rel addresses a document inside a folder
// imported into the built-in external space, returning the folder's top-level
// name and the slash-separated path inside it. It returns ok false for the
// space's standalone files.
func (s *Space) ExternalDirOf(rel string) (alias, sub string, ok bool) {
	if !s.IsExternal() || len(s.ExternalDirs) == 0 {
		return "", "", false
	}
	i := strings.IndexByte(rel, '/')
	if i <= 0 || i == len(rel)-1 {
		return "", "", false
	}
	alias = rel[:i]
	if _, exists := s.ExternalDirs[alias]; !exists {
		return "", "", false
	}
	return alias, rel[i+1:], true
}
