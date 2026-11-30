// Package search finds text in the documents of every space, for the
// command bar. An Index is an immutable snapshot of the documents' plain
// text; Refresh makes the next one, reading again only the files whose
// size or modification time changed, so it can run on a goroutine while
// the window keeps using the last snapshot.
package search

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/Ciao1019/ArcMD/internal/wiki"
)

// Root is a space's folder to index.
type Root struct {
	Space string // the space's ID
	Path  string // its folder
	// Files, when non-nil, limits indexing to an explicit collection.
	Files vault.Files
}

// Extract turns a document file's content into the plain text searched,
// blocks separated by newlines, and the page's icon. name is the file's
// name, telling .arcmd from Markdown. The app supplies it, as the document
// model and the Markdown importer live above this package.
type Extract func(name, content string) (Extracted, error)

// ExtractFile optionally extracts searchable text directly from an on-disk file
// path (such as streaming ZIP-backed EPUB/MDZ archives or PDF files without
// reading the entire binary into a Go string first). Returning handled=false
// falls back to reading content via vault.Read and calling Extract.
type ExtractFile func(name, fullPath string, size int64) (ex Extracted, handled bool, err error)

// Extracted is what the index keeps of a document: its plain text and its
// page icon, an emoji or "".
type Extracted struct {
	Text, Icon string
}

type key struct{ space, path string }

type entry struct {
	file  string
	text  string
	icon  string
	size  int64
	mod   time.Time
	space string
	path  string
}

// Index is a snapshot of the documents' text. The zero value is empty.
type Index struct {
	entries map[key]*entry
	order   []key          // spaces in the order given, then by path
	overlay map[key]string // optional live text overrides sharing immutable entries
	extra   []key          // live keys not present in entries
}

// Refresh reads the roots' documents into a new Index, reusing what prev
// holds for files whose size and modification time are unchanged. A root
// that cannot be read leaves its documents out; files that cannot be read
// or extracted are left out too: search is a convenience, never the only
// way to a document.
func Refresh(prev *Index, roots []Root, extract Extract) *Index {
	ix, _ := RefreshChanged(prev, roots, extract)
	return ix
}

// RefreshChanged behaves like Refresh and additionally reports whether the
// resulting snapshot differs from prev (new/modified entries or changed order),
// allowing callers to skip unnecessary disk cache writes when nothing changed.
func RefreshChanged(prev *Index, roots []Root, extract Extract) (*Index, bool) {
	return RefreshChangedWithFile(prev, roots, extract, nil)
}

// RefreshChangedWithFile behaves like RefreshChanged, consulting extractFile
// first when non-nil so binary formats (PDF, EPUB, MDZ) and large files can be
// indexed directly from disk without allocating intermediate whole-file strings.
func RefreshChangedWithFile(prev *Index, roots []Root, extract Extract, extractFile ExtractFile) (*Index, bool) {
	prevCap := 0
	if prev != nil {
		prevCap = len(prev.entries)
	}
	next := &Index{
		entries: make(map[key]*entry, prevCap),
		order:   make([]key, 0, prevCap),
	}
	changed := false
	for _, r := range roots {
		var docs []vault.DocStat
		if r.Files != nil {
			for _, d := range r.Files.List() {
				full, err := r.Files.Resolve(d.Path)
				if err != nil {
					continue
				}
				info, err := os.Stat(full)
				if err != nil {
					continue
				}
				docs = append(docs, vault.DocStat{Doc: d, Size: info.Size(), Modified: info.ModTime()})
			}
		} else {
			docs, _ = vault.ListStat(r.Path)
		}
		for _, d := range docs {
			k := key{r.Space, d.Path}
			root, rel := r.Path, d.Path
			if r.Files != nil {
				full, err := r.Files.Resolve(rel)
				if err != nil {
					continue
				}
				root, rel = filepath.Dir(full), filepath.Base(full)
			}
			fullFile := filepath.Join(root, filepath.FromSlash(rel))
			if prev != nil {
				if e, ok := prev.entries[k]; ok && e.file == fullFile && e.size == d.Size && e.mod.Equal(d.Modified) {
					next.entries[k] = e
					next.order = append(next.order, k)
					continue
				}
			}
			// Huge files remain discoverable by title without loading tens of
			// megabytes into memory during background indexing.
			if (vault.IsPDF(d.Path) && d.Size > 32<<20) ||
				(vault.IsEPUB(d.Path) && d.Size > 32<<20) ||
				(vault.IsMDZ(d.Path) && d.Size > 32<<20) ||
				(vault.IsHTML(d.Path) && d.Size > 16<<20) ||
				d.Size > 32<<20 {
				changed = true
				next.entries[k] = &entry{file: fullFile, size: d.Size, mod: d.Modified, space: r.Space, path: d.Path}
				next.order = append(next.order, k)
				continue
			}
			if extractFile != nil {
				ex, handled, fErr := extractFile(d.Path, fullFile, d.Size)
				if handled {
					if fErr != nil {
						continue
					}
					changed = true
					next.entries[k] = &entry{file: fullFile, text: ex.Text, icon: ex.Icon, size: d.Size, mod: d.Modified, space: r.Space, path: d.Path}
					next.order = append(next.order, k)
					continue
				}
			}
			content, err := vault.Read(root, rel)
			if err != nil {
				continue
			}
			ex, err := extract(d.Path, content)
			if err != nil {
				continue
			}
			changed = true
			next.entries[k] = &entry{file: fullFile, text: ex.Text, icon: ex.Icon, size: d.Size, mod: d.Modified, space: r.Space, path: d.Path}
			next.order = append(next.order, k)
		}
	}
	if !changed && (prev == nil || !slices.Equal(prev.order, next.order)) {
		changed = true
	}
	return next, changed
}

// Len is how many documents the index holds.
func (ix *Index) Len() int {
	if ix == nil {
		return 0
	}
	return len(ix.entries) + len(ix.extra)
}

// Hit is a document whose text holds the query.
type Hit struct {
	Space, Path string
	// Count is how many times the query appears.
	Count int
	// Snippet is the text around the first match on one line, Match the
	// byte range of the match in it.
	Snippet string
	Match   [2]int
	// Term is the matched search term used to generate Snippet/Match.
	Term string
}

// Live replaces the indexed text of one document, the one open with
// unsaved edits, for a search.
type Live struct {
	Space, Path, Text string
}

// Worth reports whether a query is long enough to search text for: two
// runes, or one that is not ASCII, as a single Chinese character is a
// word.
func Worth(query string) bool {
	q := strings.TrimSpace(query)
	n := utf8.RuneCountInString(q)
	return n >= 2 || n == 1 && q[0] >= utf8.RuneSelf
}

// WorthMulti reports whether a potentially space-separated query has at least
// one searchable term.
func WorthMulti(query string) bool {
	for _, t := range strings.Fields(strings.TrimSpace(query)) {
		if Worth(t) {
			return true
		}
	}
	return false
}

// Search finds the query literally, case-insensitively, as the editor's find box
// does, in every document. Hits come in the index's order, documents with
// more matches first, at most limit of them.
func (ix *Index) Search(query string, live *Live, limit int) []Hit {
	trimmed := strings.TrimSpace(query)
	q := []rune(strings.Map(unicode.ToLower, trimmed))
	if !Worth(query) || limit <= 0 {
		return nil
	}
	var hits []Hit
	ix.each(live, func(space, path, text string) {
		count, first := find(text, q)
		if count == 0 {
			return
		}
		snippet, match := snip(text, first, len(q))
		hits = append(hits, Hit{Space: space, Path: path, Count: count, Snippet: snippet, Match: match, Term: trimmed})
	})
	slices.SortStableFunc(hits, func(a, b Hit) int { return b.Count - a.Count })
	return hits[:min(len(hits), limit)]
}

// SearchMulti finds documents containing all whitespace-separated query terms
// (case-insensitively, AND semantics). Single-term queries behave identically
// to Search. Multi-term queries prefer lines where multiple terms co-occur.
func (ix *Index) SearchMulti(query string, live *Live, limit int) []Hit {
	rawTerms := strings.Fields(strings.TrimSpace(query))
	if len(rawTerms) == 0 || limit <= 0 || !WorthMulti(query) {
		return nil
	}
	var terms []string
	var runes [][]rune
	seenTerm := make(map[string]bool, len(rawTerms))
	for _, t := range rawTerms {
		low := strings.Map(unicode.ToLower, t)
		if seenTerm[low] {
			continue
		}
		seenTerm[low] = true
		terms = append(terms, t)
		runes = append(runes, []rune(low))
	}
	if len(terms) == 1 {
		return ix.Search(terms[0], live, limit)
	}

	type ranked struct {
		hit   Hit
		score int
	}
	var results []ranked
	firstHits := make([]int, len(runes))
	ix.each(live, func(space, path, text string) {
		totalCount := 0
		for i, q := range runes {
			c, first := find(text, q)
			if c == 0 {
				return
			}
			totalCount += c
			firstHits[i] = first
		}
		anchorIdx, anchorRune, distinctLine := bestMultiSnippetAnchor(text, runes, terms, firstHits)
		snippet, match := snip(text, anchorRune, len(runes[anchorIdx]))
		score := totalCount + distinctLine*1000
		results = append(results, ranked{
			hit:   Hit{Space: space, Path: path, Count: totalCount, Snippet: snippet, Match: match, Term: terms[anchorIdx]},
			score: score,
		})
	})
	slices.SortStableFunc(results, func(a, b ranked) int { return b.score - a.score })
	n := min(len(results), limit)
	hits := make([]Hit, n)
	for i := 0; i < n; i++ {
		hits[i] = results[i].hit
	}
	return hits
}

func bestMultiSnippetAnchor(text string, runes [][]rune, terms []string, firstHits []int) (termIdx, runePos, bestDistinct int) {
	termIdx = 0
	for i, t := range terms {
		if Worth(t) {
			termIdx = i
			break
		}
	}
	runePos = firstHits[termIdx]
	bestDistinct = 1

	docRunes := []rune(text)
	lineStart := 0
	for lineStart <= len(docRunes) {
		lineEnd := lineStart
		for lineEnd < len(docRunes) && docRunes[lineEnd] != '\n' {
			lineEnd++
		}
		line := docRunes[lineStart:lineEnd]
		distinct := 0
		earliestIdx := -1
		earliestPos := len(line) + 1
		for i, q := range runes {
			if pos := findRunesFirst(line, q); pos >= 0 {
				distinct++
				if earliestIdx < 0 || pos < earliestPos || (pos == earliestPos && Worth(terms[i]) && !Worth(terms[earliestIdx])) {
					earliestIdx = i
					earliestPos = pos
				}
			}
		}
		if distinct > bestDistinct && earliestIdx >= 0 {
			bestDistinct = distinct
			termIdx = earliestIdx
			runePos = lineStart + earliestPos
			if bestDistinct == len(runes) {
				break
			}
		}
		lineStart = lineEnd + 1
	}
	return termIdx, runePos, bestDistinct
}

func findRunesFirst(hay, needle []rune) int {
	if len(needle) == 0 || len(needle) > len(hay) {
		return -1
	}
	for i := 0; i <= len(hay)-len(needle); i++ {
		ok := true
		for j, r := range needle {
			if unicode.ToLower(hay[i+j]) != r {
				ok = false
				break
			}
		}
		if ok {
			return i
		}
	}
	return -1
}

func lowerRune(r rune) rune {
	if r < utf8.RuneSelf {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}
	return unicode.ToLower(r)
}

func decodeRuneAt(s string, pos int) (rune, int) {
	b := s[pos]
	if b < utf8.RuneSelf {
		return rune(b), 1
	}
	return utf8.DecodeRuneInString(s[pos:])
}

// find counts the non-overlapping matches of q (lowered) in text and
// returns the rune index of the first without allocating a []rune copy of text.
func find(text string, q []rune) (count, first int) {
	first = -1
	qLen := len(q)
	if qLen == 0 || len(text) < qLen {
		return 0, -1
	}
	q0 := q[0]
	bytePos := 0
	runeIdx := 0
	for bytePos < len(text) {
		r, w := decodeRuneAt(text, bytePos)
		if lowerRune(r) == q0 {
			curByte := bytePos + w
			ok := true
			for j := 1; j < qLen; j++ {
				if curByte >= len(text) {
					return count, first
				}
				rj, wj := decodeRuneAt(text, curByte)
				if lowerRune(rj) != q[j] {
					ok = false
					break
				}
				curByte += wj
			}
			if ok {
				if first < 0 {
					first = runeIdx
				}
				count++
				bytePos = curByte
				runeIdx += qLen
				continue
			}
		}
		bytePos += w
		runeIdx++
	}
	return count, first
}

// Context around a match in a snippet, in runes.
const (
	before = 18
	after  = 60
)

// snip cuts the text around the match at rune at, n runes long, onto one
// line, whitespace runs as one space, and returns it with the match's byte
// range in it.
func snip(text string, at, n int) (string, [2]int) {
	wantStart := max(0, at-before)
	prevPos := max(0, wantStart-1)
	wantEnd := at + n + after

	var prevRune rune
	hasPrev := wantStart > 0
	window := make([]rune, 0, before+n+after+4)

	bytePos := 0
	runeIdx := 0
	moreAfter := false
	for bytePos < len(text) {
		r, w := decodeRuneAt(text, bytePos)
		if hasPrev && runeIdx == prevPos {
			prevRune = r
		}
		if runeIdx >= wantStart {
			if runeIdx >= wantEnd {
				moreAfter = true
				break
			}
			window = append(window, r)
		}
		bytePos += w
		runeIdx++
	}

	localAt := min(at-wantStart, len(window))
	localEnd := min(localAt+n, len(window))
	localStart := 0
	// Start at the line the match is on when it begins close by.
	for i := localAt - 1; i >= 0; i-- {
		if window[i] == '\n' {
			localStart = i + 1
			break
		}
	}
	head := strings.TrimLeft(collapse(window[localStart:localAt]), " ")
	if wantStart+localStart > 0 {
		var beforeStart rune
		if localStart > 0 {
			beforeStart = window[localStart-1]
		} else {
			beforeStart = prevRune
		}
		if beforeStart != '\n' {
			head = "…" + head // cut inside a block, not at its start
		}
	}
	match := collapse(window[localAt:localEnd])
	tail := strings.TrimRight(collapse(window[localEnd:]), " ")
	if moreAfter {
		tail += "…"
	}
	return head + match + tail, [2]int{len(head), len(head) + len(match)}
}

// collapse turns each run of whitespace, newlines included, into a space.
func collapse(rs []rune) string {
	var b strings.Builder
	space := false
	for _, r := range rs {
		if unicode.IsSpace(r) {
			if !space {
				b.WriteByte(' ')
			}
			space = true
			continue
		}
		space = false
		b.WriteRune(r)
	}
	return b.String()
}

// each calls fn with every document's space, path and text, live's text in
// place of its indexed one, and live itself when the index lacks it.
func (ix *Index) each(live *Live, fn func(space, path, text string)) {
	seenLive := false
	if ix != nil {
		for _, k := range ix.order {
			e := ix.entries[k]
			if live != nil && live.Space == e.space && live.Path == e.path {
				seenLive = true
				fn(e.space, e.path, live.Text)
				continue
			}
			if over, ok := ix.overlay[k]; ok {
				fn(e.space, e.path, over)
				continue
			}
			fn(e.space, e.path, e.text)
		}
		for _, k := range ix.extra {
			if live != nil && live.Space == k.space && live.Path == k.path {
				seenLive = true
				fn(k.space, k.path, live.Text)
				continue
			}
			fn(k.space, k.path, ix.overlay[k])
		}
	}
	if live != nil && !seenLive {
		fn(live.Space, live.Path, live.Text)
	}
}

// Icon is the page icon of the document at path of the space, as last
// indexed, or "".
func (ix *Index) Icon(space, path string) string {
	if ix == nil {
		return ""
	}
	if e, ok := ix.entries[key{space, path}]; ok {
		return e.icon
	}
	return ""
}

// TextOf returns the indexed plain text of the document at path in space, if present.
func (ix *Index) TextOf(space, path string) (string, bool) {
	if ix == nil {
		return "", false
	}
	k := key{space, path}
	if over, ok := ix.overlay[k]; ok {
		return over, true
	}
	if e, ok := ix.entries[k]; ok {
		return e.text, true
	}
	return "", false
}

// Backlinks are the documents linking to the document named name with a
// [[name]], but for the one at self (its own space and path). Each hit's
// snippet is the line of the first link, Match the link in it.
func (ix *Index) Backlinks(name string, self Live, live *Live) []Hit {
	var hits []Hit
	ix.each(live, func(space, path, text string) {
		if space == self.Space && path == self.Path || !strings.Contains(text, "[[") {
			return
		}
		count, first, n := 0, -1, 0
		for _, l := range wiki.Links(text) {
			if wiki.Same(l.Target, name) {
				if first < 0 {
					first, n = utf8.RuneCountInString(text[:l.Start]), utf8.RuneCountInString(text[l.Start:l.End])
				}
				count++
			}
		}
		if count == 0 {
			return
		}
		snippet, match := snip(text, first, n)
		hits = append(hits, Hit{Space: space, Path: path, Count: count, Snippet: snippet, Match: match})
	})
	return hits
}

// Tagged are the documents holding the tag (case-insensitively; a tag
// holds its sub-tags, "#work" those with "#work/2026"), the snippet the
// line of the first.
func (ix *Index) Tagged(tag string, live *Live) []Hit {
	tag = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(tag), "#"))
	if tag == "" {
		return nil
	}
	var hits []Hit
	ix.each(live, func(space, path, text string) {
		if !strings.Contains(text, "#") {
			return
		}
		count, first, n := 0, -1, 0
		for _, t := range wiki.Tags(text) {
			name := strings.ToLower(t.Name)
			if name != tag && !strings.HasPrefix(name, tag+"/") {
				continue
			}
			if first < 0 {
				first, n = utf8.RuneCountInString(text[:t.Start]), utf8.RuneCountInString(text[t.Start:t.End])
			}
			count++
		}
		if count == 0 {
			return
		}
		snippet, match := snip(text, first, n)
		hits = append(hits, Hit{Space: space, Path: path, Count: count, Snippet: snippet, Match: match})
	})
	return hits
}

// TagCount is a tag and how many documents hold it.
type TagCount struct {
	Name  string
	Count int
}

// Tags are every tag of the documents, most used first, then by name,
// each spelled as first seen.
func (ix *Index) Tags(live *Live) []TagCount {
	counts := map[string]*TagCount{}
	var order []string
	ix.each(live, func(_, _, text string) {
		if !strings.Contains(text, "#") {
			return
		}
		for _, name := range wiki.TagNames(text) {
			k := strings.ToLower(name)
			if counts[k] == nil {
				counts[k] = &TagCount{Name: name}
				order = append(order, k)
			}
			counts[k].Count++
		}
	})
	out := make([]TagCount, 0, len(order))
	for _, k := range order {
		out = append(out, *counts[k])
	}
	slices.SortStableFunc(out, func(a, b TagCount) int {
		if a.Count != b.Count {
			return b.Count - a.Count
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out
}

// WithLive overlays several open documents without changing or copying the
// underlying indexed snapshot. Search, tags and backlinks all see the same
// unsaved text in O(len(live)) memory rather than cloning the workspace map.
func (ix *Index) WithLive(live []Live) *Index {
	if len(live) == 0 {
		return ix
	}
	next := &Index{
		overlay: make(map[key]string, len(live)),
	}
	if ix != nil {
		next.entries = ix.entries
		next.order = ix.order
		for k, v := range ix.overlay {
			next.overlay[k] = v
		}
		if len(ix.extra) > 0 {
			next.extra = slices.Clone(ix.extra)
		}
	}
	for _, d := range live {
		k := key{d.Space, d.Path}
		_, inBase := next.entries[k]
		_, inOver := next.overlay[k]
		if !inBase && !inOver {
			next.extra = append(next.extra, k)
		}
		next.overlay[k] = d.Text
	}
	return next
}
