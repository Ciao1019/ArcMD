// Package dashboard aggregates a space's overview data — recent documents,
// pinned entries, and task summaries extracted from Markdown and .arcmd files —
// without depending on the UI layer.
package dashboard

import (
	"os"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"

	model "github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
)

// Task is one task item extracted from a Markdown or .arcmd document.
type Task struct {
	Path      string
	DocTitle  string
	Text      string
	Checked   bool
	Line      int // 0-based line number in Markdown, or -1 for .arcmd
	TaskIndex int // 0-based ordinal of this task among all task items in the doc
	BlockID   string
	Modified  time.Time
}

// CacheEntry remembers a single file's extracted tasks and word count for its stat stamp.
type CacheEntry struct {
	ModNano int64
	Size    int64
	Tasks   []Task
	Words   int
}

// Stats summarizes a space's key metrics for the Stats widget.
type Stats struct {
	TotalDocs    int
	MarkdownDocs int
	DatabaseDocs int
	BoardDocs    int
	OtherDocs    int
	Folders      int
	PinnedCount  int
	TotalWords   int
	OpenTasks    int
	DoneTasks    int
	Recent7Days  int
}

// ActivityDay represents one calendar day cell in the space activity heatmap.
type ActivityDay struct {
	Day    time.Time // local midnight
	Count  int       // unique documents modified or opened on this day
	Level  int       // 0..4 intensity level
	Future bool      // day after today in the trailing calendar week
	Today  bool
}

// ActivitySummary aggregates recent writing and reading cadence across a space.
type ActivitySummary struct {
	Days        []ActivityDay // weeks*7 entries ordered oldest -> newest (Mon..Sun per week)
	Weeks       int
	ActiveDays  int
	StreakDays  int
	WeekUpdated int
	TotalWords  int
}

// ComputeActivity builds a weeks*7 (Monday..Sunday) activity heatmap ending on
// the week containing now. Each unique (day, doc path) touched via Modified or
// recentOpened increments that day's activity count.
func ComputeActivity(docs []*vault.Node, recentOpened map[string]int64, stats Stats, now time.Time, weeks int) ActivitySummary {
	if weeks <= 0 {
		weeks = 20
	}
	if now.IsZero() {
		now = time.Now()
	}
	loc := now.Location()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	// Monday = 0 .. Sunday = 6
	wd := (int(today.Weekday()) + 6) % 7
	endSunday := today.AddDate(0, 0, 6-wd)
	startMonday := endSunday.AddDate(0, 0, -(weeks*7 - 1))

	type dayDoc struct {
		dayIdx int
		path   string
	}
	seen := make(map[dayDoc]struct{}, len(docs)*2)
	counts := make([]int, weeks*7)
	addTouch := func(ts time.Time, p string) {
		if ts.IsZero() || p == "" {
			return
		}
		d := ts.In(loc)
		midnight := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, loc)
		idx := int(midnight.Sub(startMonday).Hours() / 24)
		if idx < 0 || idx >= len(counts) {
			return
		}
		key := dayDoc{idx, p}
		if _, dup := seen[key]; dup {
			return
		}
		seen[key] = struct{}{}
		counts[idx]++
	}
	for _, n := range docs {
		if n == nil || n.Dir {
			continue
		}
		if !n.Modified.IsZero() {
			addTouch(n.Modified, n.Path)
		}
		if ns := recentOpened[n.Path]; ns > 0 {
			addTouch(time.Unix(0, ns), n.Path)
		}
	}

	days := make([]ActivityDay, weeks*7)
	activeDays := 0
	todayIdx := -1
	for i := range days {
		day := startMonday.AddDate(0, 0, i)
		future := day.After(today)
		isToday := day.Equal(today)
		if isToday {
			todayIdx = i
		}
		cnt := counts[i]
		lvl := 0
		if !future {
			switch {
			case cnt >= 5:
				lvl = 4
			case cnt >= 3:
				lvl = 3
			case cnt == 2:
				lvl = 2
			case cnt == 1:
				lvl = 1
			}
			if cnt > 0 {
				activeDays++
			}
		}
		days[i] = ActivityDay{
			Day:    day,
			Count:  cnt,
			Level:  lvl,
			Future: future,
			Today:  isToday,
		}
	}

	streak := 0
	if todayIdx >= 0 {
		start := todayIdx
		if counts[start] == 0 && start > 0 && counts[start-1] > 0 {
			start--
		}
		for i := start; i >= 0 && counts[i] > 0; i-- {
			streak++
		}
	}

	return ActivitySummary{
		Days:        days,
		Weeks:       weeks,
		ActiveDays:  activeDays,
		StreakDays:  streak,
		WeekUpdated: stats.Recent7Days,
		TotalWords:  stats.TotalWords,
	}
}

// PinnedEntry is a resolved pinned document or folder for the dashboard.
type PinnedEntry struct {
	Node     *vault.Node
	DocCount int       // total nested documents when Node.Dir is true
	Latest   string    // path of most recently modified document inside folder
	Modified time.Time // file or latest nested document mod time
}

// RecentDocs returns documents sorted by last-opened time (newest first) using
// opened (Unix nanoseconds per path). Documents that have been opened always
// precede unopened ones; unopened documents fall back to Modified descending,
// then path ascending. Capped at limit when limit > 0.
func RecentDocs(docs []*vault.Node, opened map[string]int64, limit int) []*vault.Node {
	if len(docs) == 0 {
		return nil
	}
	out := slices.Clone(docs)
	slices.SortFunc(out, func(a, b *vault.Node) int {
		oa, ob := opened[a.Path], opened[b.Path]
		if oa != ob {
			if oa > ob {
				return -1
			}
			return 1
		}
		if !a.Modified.Equal(b.Modified) {
			if a.Modified.After(b.Modified) {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Path), strings.ToLower(b.Path))
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// PinnedEntries resolves sp.Pins in order against tree.
func PinnedEntries(sp *space.Space, tree []*vault.Node) []PinnedEntry {
	if sp == nil || len(sp.Pins) == 0 {
		return nil
	}
	out := make([]PinnedEntry, 0, len(sp.Pins))
	for _, rel := range sp.Pins {
		n := vault.Find(tree, rel)
		if n == nil {
			continue
		}
		entry := PinnedEntry{
			Node:     n,
			Modified: n.Modified,
		}
		if n.Dir {
			entry.DocCount, entry.Latest, entry.Modified = summarizeFolder(n)
		}
		out = append(out, entry)
	}
	return out
}

func summarizeFolder(dir *vault.Node) (count int, latestPath string, latestMod time.Time) {
	latestMod = dir.Modified
	var walk func([]*vault.Node)
	walk = func(nodes []*vault.Node) {
		for _, n := range nodes {
			if n.Dir {
				walk(n.Children)
				continue
			}
			count++
			if latestPath == "" || n.Modified.After(latestMod) || (n.Modified.Equal(latestMod) && n.Path < latestPath) {
				latestPath = n.Path
				latestMod = n.Modified
			}
		}
	}
	walk(dir.Children)
	return count, latestPath, latestMod
}

// IsTaskScannable reports whether a document file can hold Markdown/ArcMD tasks.
func IsTaskScannable(rel string) bool {
	if vault.IsDatabase(rel) || vault.IsWhiteboard(rel) || vault.IsPDF(rel) || vault.IsBook(rel) || vault.IsMDZ(rel) {
		return false
	}
	ext := strings.ToLower(path.Ext(rel))
	return ext == ".md" || ext == ".markdown" || ext == ".arcmd"
}

// ScanSpace scans all Markdown and .arcmd documents of a space for tasks and
// word counts, reusing cached results for files whose modification time and
// size are unchanged.
func ScanSpace(root string, externalFiles map[string]string, docs []*vault.Node, prev map[string]CacheEntry) ([]Task, map[string]CacheEntry) {
	nextCache := make(map[string]CacheEntry, len(docs))
	var tasks []Task
	ext := vault.Files(externalFiles)
	for _, n := range docs {
		if n == nil || n.Dir || !IsTaskScannable(n.Path) {
			continue
		}
		var full string
		var err error
		if externalFiles != nil {
			full, err = ext.Resolve(n.Path)
		} else {
			full, err = vault.Resolve(root, n.Path)
		}
		if err != nil {
			continue
		}
		fi, err := os.Stat(full)
		if err != nil || fi.IsDir() {
			continue
		}
		mod := fi.ModTime()
		modNano, size := mod.UnixNano(), fi.Size()
		if cached, ok := prev[n.Path]; ok && cached.ModNano == modNano && cached.Size == size {
			nextCache[n.Path] = cached
			tasks = append(tasks, cached.Tasks...)
			continue
		}
		raw, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		var extracted []Task
		var words int
		if strings.EqualFold(path.Ext(n.Path), ".arcmd") {
			if doc, err := model.Decode(string(raw)); err == nil {
				extracted = ExtractDocumentTasks(n.Path, doc, mod)
				words = CountWords(doc.PlainText())
			}
		} else {
			src := string(raw)
			extracted = ExtractMarkdownTasks(n.Path, src, mod)
			words = CountMarkdownWords(src)
		}
		nextCache[n.Path] = CacheEntry{
			ModNano: modNano,
			Size:    size,
			Tasks:   extracted,
			Words:   words,
		}
		tasks = append(tasks, extracted...)
	}
	SortTasks(tasks)
	return tasks, nextCache
}

// CountWords counts CJK characters individually and contiguous non-CJK
// alphanumeric sequences as words, matching ArcMD's reading statistics.
func CountWords(s string) int {
	count := 0
	inWord := false
	for _, r := range s {
		if isCJKRune(r) {
			if inWord {
				inWord = false
			}
			count++
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if !inWord {
				count++
				inWord = true
			}
		} else {
			inWord = false
		}
	}
	return count
}

// CountMarkdownWords counts words in a Markdown document, skipping YAML frontmatter.
func CountMarkdownWords(content string) int {
	lines := strings.Split(content, "\n")
	start := skipFrontmatterLines(lines)
	if start > 0 && start <= len(lines) {
		return CountWords(strings.Join(lines[start:], "\n"))
	}
	return CountWords(content)
}

func isCJKRune(r rune) bool {
	return (r >= 0x4E00 && r <= 0x9FFF) ||
		(r >= 0x3400 && r <= 0x4DBF) ||
		(r >= 0x3040 && r <= 0x30FF) ||
		(r >= 0xAC00 && r <= 0xD7AF)
}

// ComputeStats aggregates space-wide metrics for the Stats dashboard widget.
func ComputeStats(tree []*vault.Node, docs []*vault.Node, pins []PinnedEntry, tasks []Task, cache map[string]CacheEntry, liveWords map[string]int, now time.Time) Stats {
	var st Stats
	st.TotalDocs = len(docs)
	st.PinnedCount = len(pins)
	st.OpenTasks, st.DoneTasks = CountTasks(tasks)

	var countFolders func([]*vault.Node)
	countFolders = func(nodes []*vault.Node) {
		for _, n := range nodes {
			if n != nil && n.Dir {
				st.Folders++
				countFolders(n.Children)
			}
		}
	}
	countFolders(tree)

	cutoff := now.Add(-7 * 24 * time.Hour)
	for _, n := range docs {
		if n == nil || n.Dir {
			continue
		}
		switch {
		case vault.IsDatabase(n.Path):
			st.DatabaseDocs++
		case vault.IsWhiteboard(n.Path):
			st.BoardDocs++
		case IsTaskScannable(n.Path):
			st.MarkdownDocs++
		default:
			st.OtherDocs++
		}
		if !n.Modified.IsZero() && !now.IsZero() && !n.Modified.Before(cutoff) {
			st.Recent7Days++
		}
		if w, ok := liveWords[n.Path]; ok {
			st.TotalWords += w
		} else if c, ok := cache[n.Path]; ok {
			st.TotalWords += c.Words
		}
	}
	return st
}

// MergeLiveTasks overlays live tasks from open resident documents onto diskTasks.
func MergeLiveTasks(diskTasks []Task, liveByPath map[string][]Task) []Task {
	if len(liveByPath) == 0 {
		return diskTasks
	}
	out := make([]Task, 0, len(diskTasks)+8)
	for _, t := range diskTasks {
		if _, replaced := liveByPath[t.Path]; replaced {
			continue
		}
		out = append(out, t)
	}
	for _, list := range liveByPath {
		out = append(out, list...)
	}
	SortTasks(out)
	return out
}

// SortTasks orders tasks by document modification time (newest first), then
// path, then task ordinal within the document.
func SortTasks(tasks []Task) {
	slices.SortFunc(tasks, func(a, b Task) int {
		if !a.Modified.Equal(b.Modified) {
			if a.Modified.After(b.Modified) {
				return -1
			}
			return 1
		}
		if a.Path != b.Path {
			return strings.Compare(strings.ToLower(a.Path), strings.ToLower(b.Path))
		}
		if a.TaskIndex < b.TaskIndex {
			return -1
		}
		if a.TaskIndex > b.TaskIndex {
			return 1
		}
		return 0
	})
}

// CountTasks returns the number of unchecked and checked tasks.
func CountTasks(tasks []Task) (open, done int) {
	for _, t := range tasks {
		if t.Checked {
			done++
		} else {
			open++
		}
	}
	return open, done
}

// ExtractDocumentTasks extracts task blocks from a structured Document.
func ExtractDocumentTasks(rel string, doc *model.Document, mod time.Time) []Task {
	if doc == nil {
		return nil
	}
	title := vault.Title(rel)
	var out []Task
	ordinal := 0
	var walk func([]*model.Block)
	walk = func(blocks []*model.Block) {
		for _, b := range blocks {
			if b == nil {
				continue
			}
			if b.Kind == "task" {
				text := strings.TrimSpace(b.Text())
				if text != "" {
					out = append(out, Task{
						Path:      rel,
						DocTitle:  title,
						Text:      text,
						Checked:   b.Checked,
						Line:      -1,
						TaskIndex: ordinal,
						BlockID:   b.ID,
						Modified:  mod,
					})
				}
				ordinal++
			}
			if len(b.Children) > 0 {
				walk(b.Children)
			}
		}
	}
	walk(doc.Blocks)
	return out
}

type mdTaskMatch struct {
	boxOffset int // byte index of the character inside [ ] / [x] within the line
	checked   bool
	text      string
}

// ExtractMarkdownTasks scans Markdown text for GFM task list items, skipping
// YAML frontmatter and fenced code blocks.
func ExtractMarkdownTasks(rel, content string, mod time.Time) []Task {
	lines := strings.Split(content, "\n")
	title := vault.Title(rel)
	var out []Task
	ordinal := 0
	inFence := false
	var fenceChar byte
	fenceLen := 0
	startLine := skipFrontmatterLines(lines)
	for i := startLine; i < len(lines); i++ {
		line := strings.TrimSuffix(lines[i], "\r")
		if ch, n, ok := parseFenceLine(line); ok {
			if !inFence {
				inFence, fenceChar, fenceLen = true, ch, n
				continue
			}
			if ch == fenceChar && n >= fenceLen && strings.TrimSpace(trimFenceChars(line, ch)) == "" {
				inFence = false
				continue
			}
		}
		if inFence {
			continue
		}
		m, ok := parseMarkdownTaskLine(line)
		if !ok {
			continue
		}
		clean := cleanInlineMarkdown(m.text)
		if clean != "" {
			out = append(out, Task{
				Path:      rel,
				DocTitle:  title,
				Text:      clean,
				Checked:   m.checked,
				Line:      i,
				TaskIndex: ordinal,
				Modified:  mod,
			})
		}
		ordinal++
	}
	return out
}

// ToggleMarkdownTask flips a task's checkbox in Markdown content to wantChecked,
// preserving all surrounding formatting and line endings. It checks the exact
// line first, and falls back to taskIndex if lines shifted.
func ToggleMarkdownTask(content string, line, taskIndex int, wantChecked bool) (string, bool) {
	lines := strings.Split(content, "\n")
	startLine := skipFrontmatterLines(lines)

	// Collect all valid task lines outside fences and frontmatter.
	type loc struct {
		lineIdx   int
		boxOffset int
		checked   bool
	}
	var locs []loc
	inFence := false
	var fenceChar byte
	fenceLen := 0
	for i := startLine; i < len(lines); i++ {
		raw := strings.TrimSuffix(lines[i], "\r")
		if ch, n, ok := parseFenceLine(raw); ok {
			if !inFence {
				inFence, fenceChar, fenceLen = true, ch, n
				continue
			}
			if ch == fenceChar && n >= fenceLen && strings.TrimSpace(trimFenceChars(raw, ch)) == "" {
				inFence = false
				continue
			}
		}
		if inFence {
			continue
		}
		if m, ok := parseMarkdownTaskLine(raw); ok {
			locs = append(locs, loc{lineIdx: i, boxOffset: m.boxOffset, checked: m.checked})
		}
	}

	target := -1
	for i, l := range locs {
		if l.lineIdx == line {
			target = i
			break
		}
	}
	if target < 0 && taskIndex >= 0 && taskIndex < len(locs) {
		target = taskIndex
	}
	if target < 0 {
		return content, false
	}
	l := locs[target]
	if l.checked == wantChecked {
		return content, true
	}
	b := []byte(lines[l.lineIdx])
	if wantChecked {
		b[l.boxOffset] = 'x'
	} else {
		b[l.boxOffset] = ' '
	}
	lines[l.lineIdx] = string(b)
	return strings.Join(lines, "\n"), true
}

func skipFrontmatterLines(lines []string) int {
	if len(lines) < 2 || strings.TrimSpace(strings.TrimSuffix(lines[0], "\r")) != "---" {
		return 0
	}
	for i := 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(strings.TrimSuffix(lines[i], "\r"))
		if trimmed == "---" || trimmed == "..." {
			return i + 1
		}
	}
	return 0
}

func parseFenceLine(line string) (byte, int, bool) {
	s := strings.TrimLeft(line, " \t")
	if len(s) < 3 || (s[0] != '`' && s[0] != '~') {
		return 0, 0, false
	}
	ch := s[0]
	n := 0
	for n < len(s) && s[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, false
	}
	// Backtick info strings cannot contain backticks per CommonMark.
	if ch == '`' && strings.IndexByte(s[n:], '`') >= 0 {
		return 0, 0, false
	}
	return ch, n, true
}

func trimFenceChars(line string, ch byte) string {
	s := strings.TrimLeft(line, " \t")
	for len(s) > 0 && s[0] == ch {
		s = s[1:]
	}
	return s
}

func parseMarkdownTaskLine(line string) (mdTaskMatch, bool) {
	i := 0
	// Leading indentation and optional blockquote markers.
	for i < len(line) {
		for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
			i++
		}
		if i < len(line) && line[i] == '>' {
			i++
			continue
		}
		break
	}
	if i >= len(line) {
		return mdTaskMatch{}, false
	}
	// Bullet marker (-, *, +) or ordered list marker (1., 1)).
	switch line[i] {
	case '-', '*', '+':
		i++
	default:
		if line[i] < '0' || line[i] > '9' {
			return mdTaskMatch{}, false
		}
		for i < len(line) && line[i] >= '0' && line[i] <= '9' {
			i++
		}
		if i >= len(line) || (line[i] != '.' && line[i] != ')') {
			return mdTaskMatch{}, false
		}
		i++
	}
	// At least one space or tab after marker.
	ws := i
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i == ws || i+3 > len(line) {
		return mdTaskMatch{}, false
	}
	if line[i] != '[' || line[i+2] != ']' {
		return mdTaskMatch{}, false
	}
	mark := line[i+1]
	var checked bool
	switch mark {
	case ' ':
		checked = false
	case 'x', 'X':
		checked = true
	default:
		return mdTaskMatch{}, false
	}
	boxOffset := i + 1
	i += 3
	if i < len(line) && line[i] != ' ' && line[i] != '\t' {
		return mdTaskMatch{}, false
	}
	text := strings.TrimSpace(line[i:])
	return mdTaskMatch{
		boxOffset: boxOffset,
		checked:   checked,
		text:      text,
	}, true
}

// cleanInlineMarkdown simplifies common inline Markdown markers for crisp
// single-line display in the dashboard summary.
func cleanInlineMarkdown(s string) string {
	if s == "" {
		return ""
	}
	var out strings.Builder
	out.Grow(len(s))
	for i := 0; i < len(s); {
		// Wiki link: [[target|alias]] or [[target]]
		if i+1 < len(s) && s[i] == '[' && s[i+1] == '[' {
			if end := strings.Index(s[i+2:], "]]"); end >= 0 {
				inner := s[i+2 : i+2+end]
				if _, alias, ok := strings.Cut(inner, "|"); ok && strings.TrimSpace(alias) != "" {
					out.WriteString(strings.TrimSpace(alias))
				} else {
					out.WriteString(strings.TrimSpace(inner))
				}
				i += 2 + end + 2
				continue
			}
		}
		// Markdown link: [label](url)
		if s[i] == '[' {
			if mid := strings.Index(s[i+1:], "]("); mid >= 0 {
				rest := s[i+1+mid+2:]
				if closeParen := strings.IndexByte(rest, ')'); closeParen >= 0 {
					out.WriteString(s[i+1 : i+1+mid])
					i += 1 + mid + 2 + closeParen + 1
					continue
				}
			}
		}
		// Inline code: `code`
		if s[i] == '`' {
			if end := strings.IndexByte(s[i+1:], '`'); end >= 0 {
				out.WriteString(s[i+1 : i+1+end])
				i += end + 2
				continue
			}
		}
		// Bold / italic / strike pairs: **, __, ~~
		if i+1 < len(s) && ((s[i] == '*' && s[i+1] == '*') || (s[i] == '_' && s[i+1] == '_') || (s[i] == '~' && s[i+1] == '~')) {
			delim := s[i : i+2]
			if end := strings.Index(s[i+2:], delim); end > 0 {
				out.WriteString(cleanInlineMarkdown(s[i+2 : i+2+end]))
				i += 2 + end + 2
				continue
			}
		}
		out.WriteByte(s[i])
		i++
	}
	return strings.TrimSpace(out.String())
}
