package vault

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Ciao1019/ArcMD/internal/fsutil"
)

// Files is an explicit collection of local names mapped to absolute files.
// Names may carry slash-separated folders for documents inside an imported
// directory; it never traverses their parent directories. Callers own the map
// and must copy it before handing it to a worker.
type Files map[string]string

// validExternalRel reports whether rel is a clean slash-separated relative
// path: no absolute or parent segments, no backslashes, and no empty parts.
func validExternalRel(rel string) bool {
	if rel == "" || strings.ContainsAny(rel, "\\\x00") || strings.HasPrefix(rel, "/") || strings.HasSuffix(rel, "/") {
		return false
	}
	if path.Clean(rel) != rel {
		return false
	}
	for seg := range strings.SplitSeq(rel, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// Resolve accepts only registered document names. Ordinary vault.Resolve
// retains its folder boundary; external files do not weaken that boundary.
func (f Files) Resolve(rel string) (string, error) {
	full, ok := f[rel]
	if !ok || !validExternalRel(rel) || !IsDocument(rel) || !filepath.IsAbs(full) || !IsDocument(full) {
		return "", ErrOutside
	}
	return filepath.Clean(full), nil
}

// List returns registered documents in stable name order, including missing
// files so the user can remove their entries or reconnect their storage.
func (f Files) List() []Doc {
	var docs []Doc
	for rel := range f {
		if _, err := f.Resolve(rel); err == nil {
			docs = append(docs, Doc{Path: rel})
		}
	}
	slices.SortFunc(docs, func(a, b Doc) int { return strings.Compare(a.Path, b.Path) })
	return docs
}

// Missing reports whether the registered file at rel is missing on disk or
// has been replaced by a directory. Permission and other non-existence errors
// return false so temporarily unreadable files are not treated as missing.
func (f Files) Missing(rel string) bool {
	full, err := f.Resolve(rel)
	if err != nil {
		return false
	}
	return isMissingExternalPath(full)
}

func isMissingExternalPath(full string) bool {
	info, err := os.Stat(full)
	if err == nil {
		return info.IsDir()
	}
	return fsutil.IsMissingFile(full, err)
}

// Tree builds the folders of the registered paths: standalone names stay at
// the top level while paths with folders become nested folder nodes.
func (f Files) Tree() []*Node {
	var roots []*Node
	dirs := map[string]*Node{}
	var dirNode func(rel string) *Node
	dirNode = func(rel string) *Node {
		if n, ok := dirs[rel]; ok {
			return n
		}
		n := &Node{Name: path.Base(rel), Path: rel, Dir: true}
		dirs[rel] = n
		if parent := path.Dir(rel); parent != "." {
			p := dirNode(parent)
			p.Children = append(p.Children, n)
		} else {
			roots = append(roots, n)
		}
		return n
	}
	for _, d := range f.List() {
		n := &Node{Name: path.Base(d.Path), Path: d.Path}
		full := f[d.Path]
		if info, err := os.Stat(full); err == nil {
			if info.IsDir() {
				n.Missing = true
			} else {
				n.Modified = info.ModTime()
			}
		} else if fsutil.IsMissingFile(full, err) {
			n.Missing = true
		}
		if i := strings.LastIndexByte(d.Path, '/'); i > 0 {
			parent := dirNode(d.Path[:i])
			parent.Children = append(parent.Children, n)
		} else {
			roots = append(roots, n)
		}
	}
	var arrange func([]*Node) time.Time
	arrange = func(nodes []*Node) time.Time {
		var latest time.Time
		for _, n := range nodes {
			if n.Dir {
				t := arrange(n.Children)
				n.Modified = t
				if t.After(latest) {
					latest = t
				}
			} else if n.Modified.After(latest) {
				latest = n.Modified
			}
		}
		slices.SortStableFunc(nodes, func(a, b *Node) int {
			if a.Dir != b.Dir {
				if a.Dir {
					return -1
				}
				return 1
			}
			return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		})
		return latest
	}
	arrange(roots)
	return roots
}
