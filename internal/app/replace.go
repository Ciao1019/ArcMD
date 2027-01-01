package app

// Find and replace across documents (⇧⌘R, the command bar): the text is
// found as the find box finds it, ignoring case, in the active space or
// every space, each document listed with how many times and where; 全部替换
// changes every native document, an open one through its editor as one
// step of its history, the others on disk past the conflict check, and a
// toast offers to put them back. Markdown documents are listed but kept
// byte for byte, as everywhere else: they change once converted.

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Ciao1019/ArcMD/internal/fsutil"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/search"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/uiscroll"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// replaceState is the window of the find and replace across documents.
type replaceState struct {
	open       bool
	find, with string
	// everywhere searches every space, not only the active one.
	everywhere bool
}

// replaceLimit is how many documents the window lists and changes at most.
const replaceLimit = 500

// openReplaceAll shows the window, starting from the open document's
// selection when it has one.
func (a *App) openReplaceAll() {
	defer a.modelChanged()
	a.replace.open = true
	if d := a.doc; d != nil && d.loadErr == nil {
		if d.source && d.sourceInit {
			if sel := runeSlice(d.preview, d.sourceSelStart, d.sourceSelEnd); sel != "" && !strings.ContainsAny(sel, "\n\r") && utf8.RuneCountInString(sel) <= 80 {
				a.replace.find = sel
			}
			return
		}
		if sel := d.ed.Selection().Range; sel.Start != sel.End {
			if text, _ := d.ed.TextForRange(sel); !strings.ContainsAny(text, "\n ") && utf8.RuneCountInString(text) <= 80 {
				a.replace.find = text
			}
		}
	}
}

// replaceHits are the documents holding what is to be found, in scope.
func (a *App) replaceHits() []search.Hit {
	r := &a.replace
	if !search.Worth(r.find) {
		return nil
	}
	active := a.state.ActiveSpace()
	return a.liveIndex().SearchExact(r.find, func(id string) bool {
		return r.everywhere || active != nil && id == active.ID
	}, replaceLimit)
}

// foldMatches are the byte ranges of every match of find in s, ignoring case as
// the find box does.
func foldMatches(s, find string) [][2]int {
	q := []rune(strings.Map(unicode.ToLower, find))
	if len(q) == 0 {
		return nil
	}
	var out [][2]int
	for at := 0; at < len(s); {
		end, matched := at, 0
		for _, want := range q {
			r, size := utf8.DecodeRuneInString(s[end:])
			if size == 0 || unicode.ToLower(r) != want {
				break
			}
			end += size
			matched++
		}
		if matched == len(q) {
			out = append(out, [2]int{at, end})
			at = end
			continue
		}
		_, size := utf8.DecodeRuneInString(s[at:])
		at += size
	}
	return out
}

// replaceFold replaces every match of find in s, and says how many there were.
func replaceFold(s, find, with string) (string, int) {
	matches := foldMatches(s, find)
	if len(matches) == 0 {
		return s, 0
	}
	var out strings.Builder
	at := 0
	for _, m := range matches {
		out.WriteString(s[at:m[0]])
		out.WriteString(with)
		at = m[1]
	}
	out.WriteString(s[at:])
	return out.String(), len(matches)
}

// replacedFile is a document changed on disk, with its text before and
// after, to put back when nothing changed it since.
type replacedFile struct {
	space, rel    string
	before, after string
}

// replacedDoc is an open document that was changed, with its last step then and
// what its file held, which is without the change.
type replacedDoc struct {
	d    *document
	step uint64
	disk string
}

func replacedNow(d *document) replacedDoc { return replacedDoc{d, d.lastStep(), d.diskText} }

// lastStep changes with every edit of the document, but not when a section is
// folded or a whiteboard is moved, which undo does not take back.
func (d *document) lastStep() uint64 {
	if d.isWhiteboard() {
		return d.board.Version()
	}
	return d.ed.Engine.UndoID()
}

// replaceEverywhere replaces in every native document of the hits, and
// offers to undo it.
func (a *App) replaceEverywhere() {
	r := a.replace
	hits := a.replaceHits()
	if len(hits) == 0 {
		return
	}
	resident := map[place]*document{}
	for _, d := range a.residentDocuments() {
		if d.loadErr == nil {
			resident[place{d.space.ID, d.rel}] = d
		}
	}
	count, docs, skipped, failed := 0, 0, 0, 0
	var files []replacedFile
	var edited []replacedDoc
	for _, h := range hits {
		sp := a.state.Get(h.Space)
		if sp == nil {
			continue
		}
		n := 0
		change := func(s string) string {
			out, k := replaceFold(s, r.find, r.with)
			n += k
			return out
		}
		replace := func(d *document) bool {
			if d.isWhiteboard() {
				return d.board.MapText(func(s string) string {
					// The index has the text of an element without the spaces around it.
					text := strings.TrimSpace(s)
					before, after, _ := strings.Cut(s, text)
					return before + change(text) + after
				})
			}
			// A match may have formatting in the middle, as in the find box.
			before := d.ed.Revision()
			n = d.ed.Engine.ReplaceMatches(func(s string) [][2]int { return foldMatches(s, r.find) }, r.with)
			return d.ed.Revision() != before
		}
		if sp.IsReadOnly(h.Path) || vault.IsPDF(h.Path) || vault.IsBook(h.Path) || vault.IsMDZ(h.Path) {
			skipped++
			continue
		}
		if d := resident[place{h.Space, h.Path}]; d != nil {
			if d.isPDF() || d.isBook() || d.isMDZ() || d.isDatabase() {
				skipped++
				continue
			}
			if d.isWhiteboard() {
				if d.boardReadOnly {
					skipped++
					continue
				}
				if replace(d) {
					count, docs = count+n, docs+1
					edited = append(edited, replacedNow(d))
				}
				continue
			}
			if d.ed.ReadOnly {
				skipped++
				continue
			}
			if d.sourceHasPendingEdits() {
				d.syncSourceToModel()
			}
			if replace(d) {
				if d.source {
					d.refreshSourceFromModel()
				}
				count, docs = count+n, docs+1
				edited = append(edited, replacedNow(d))
			}
			continue
		}
		before, err := readFile(sp, h.Path)
		if err != nil {
			failed++
			continue
		}
		d := a.openDoc(sp, h.Path, before, false)
		if d.loadErr != nil {
			continue
		}
		if d.isDatabase() {
			skipped++
			continue
		}
		if !replace(d) {
			continue
		}
		if err := d.save(); err != nil {
			failed++
			a.notify("替换 %s 失败。%v", h.Path, err)
			continue
		}
		after, _ := readFile(sp, d.rel)
		files = append(files, replacedFile{sp.ID, d.rel, before, after})
		count, docs = count+n, docs+1
	}
	a.refreshSearch()
	note := ""
	if skipped > 0 {
		note = fmt.Sprintf(i18n.T("，跳过 %d 篇只读文档"), skipped)
	}
	if failed > 0 {
		note += fmt.Sprintf(i18n.T("，%d 篇失败"), failed)
	}
	if docs == 0 {
		a.notify("没有可替换的文档%s。", note)
		return
	}
	a.replace.open = false
	a.offerUndo(fmt.Sprintf(i18n.T("已在 %d 篇文档中替换 %d 处%s"), docs, count, note), fmt.Sprintf(i18n.T("「%s」→「%s」"), r.find, r.with), func() {
		a.undoReplace(files, edited)
	})
}

// undoReplace puts back the documents a replace changed when they still hold
// what it wrote: the open ones through their editors' undo.
func (a *App) undoReplace(files []replacedFile, edited []replacedDoc) {
	kept := 0
	resident := a.residentDocuments()
	// A file that was opened since and has edits it does not hold yet would be in
	// conflict with them if it changed now.
	unsaved := func(space, rel string) bool {
		d := a.residentDocument(space, rel)
		return d != nil && d.dirty()
	}
	for _, e := range edited {
		d := e.d
		closed := !slices.Contains(resident, d)
		if closed {
			d.waitAsyncSave()
			// Closed without saving, which took the replace back too, unless it
			// was saved before the edits that were thrown away.
			if d.dirty() && (d.lastStep() == e.step || d.diskText == e.disk) {
				continue
			}
		}
		// The last step of its history is another one after an edit.
		if d.lastStep() != e.step || d.space.IsReadOnly(d.rel) || !d.isWhiteboard() && d.sourceHasPendingEdits() ||
			closed && unsaved(d.space.ID, d.rel) {
			kept++
			continue
		}
		if d.isWhiteboard() {
			d.board.Undo()
		} else {
			d.ed.Undo()
			if d.source {
				d.refreshSourceFromModel()
			}
		}
		// Nothing else saves a document that was closed since.
		if closed && d.save() != nil {
			kept++
		}
	}
	for _, f := range files {
		sp := a.state.Get(f.space)
		if sp == nil || sp.IsReadOnly(f.rel) || unsaved(f.space, f.rel) {
			kept++
			continue
		}
		done := fsutil.Exclusive()
		now, err := readFile(sp, f.rel)
		if err != nil || now != f.after {
			kept++ // changed since: leave it
		} else if err := writeFile(sp, f.rel, f.before); err != nil {
			kept++
		}
		done()
	}
	a.refreshSearch()
	if kept > 0 {
		a.notify("%d 篇文档在替换后又被修改，没有撤销。", kept)
	}
}

// replaceView is the window.
func (a *App) replaceView() {
	c := ui.Current()
	r := &a.replace
	if !r.open {
		return
	}

	w, h := c.Size().Peek().Width, c.Size().Peek().Height
	type query struct {
		text string
		all  bool
	}
	// Another search starts at the top of its list, other colors do not.
	var (
		listed   query
		scrolled = ui.NewScrollState()
	)
	a.spaceModal("replace-all", &r.open, func(t *ui.Theme) {
		ui.Column().Key("replace-body").Style(style.Width(min(620, w-t.Space(20))), style.Height(min(520, h-t.Space(20)))).Style(style.Gap(12)).Children(func() {
			ui.Text(i18n.T("在所有文档中查找和替换")).Style(style.FontSize(16), style.FontWeight(600))
			ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
				ui.Text(i18n.T("查找")).Style(style.Width(36), style.TextColor(t.TextMuted))
				find := a.textInput(&r.find).Placeholder(i18n.T("要查找的文字（不区分大小写）")).Style(style.Grow(1))
				a.opensOn(find.Label(i18n.T("查找")))
			})
			ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
				ui.Text(i18n.T("替换")).Style(style.Width(36), style.TextColor(t.TextMuted))
				a.textInput(&r.with).Placeholder(i18n.T("替换为（留空即删除）")).Style(style.Grow(1)).Label(i18n.T("替换为"))
			})
			scope := 0
			if r.everywhere {
				scope = 1
			}
			ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
				ui.Text(i18n.T("范围")).Style(style.Width(36), style.TextColor(t.TextMuted))
				choice := ui.NewSignal(scope)
				ui.Segmented(choice, i18n.T("当前空间"), i18n.T("所有空间")).Key("replace-scope").Label(i18n.T("范围")).OnChange(func() { r.everywhere = choice.Peek() == 1; a.modelChanged() })
			})
			ui.DynamicOn(func() query {
				a.watchModel()
				return query{r.find, r.everywhere}
			}, func(q query) {
				if q != listed {
					listed, scrolled = q, ui.NewScrollState()
				}
				hits := a.replaceHits()
				total := 0
				for _, hit := range hits {
					total += hit.Count
				}
				var hitsScroll ui.Element
				ui.Column().Key("replace-hits-wrap").Style(style.Grow(1), style.MinHeight(0)).Children(func() {
					hitsScroll = ui.ScrollView().Key("replace-hits").Style(style.Grow(1), style.MinHeight(0), style.Padding(2, uiscroll.Gutter, 2, 2))
					uiscroll.Attach(hitsScroll, uiscroll.Options{Vertical: true, Track: scrolled})
				})
				hitsScroll.Children(func() {
					ui.Column().Style(style.Gap(2)).Children(func() {
						switch {
						case !search.Worth(r.find):
							ui.Text(i18n.T("输入至少两个字符（或一个汉字）开始查找。")).Style(style.FontSize(13), style.TextColor(t.TextMuted), style.Padding(16, 4))
						case len(hits) == 0:
							ui.Text(fmt.Sprintf(i18n.T("没有找到「%s」。"), r.find)).Style(style.FontSize(13), style.TextColor(t.TextMuted), style.Padding(16, 4))
						}
						for _, hit := range hits {
							a.replaceRow(hit)
						}
					})
				})
				ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
					summary := ""
					if len(hits) > 0 {
						summary = fmt.Sprintf(i18n.T("%d 篇文档，共 %d 处"), len(hits), total)
					}
					ui.Text(summary).Style(style.FontSize(12), style.TextColor(t.TextMuted), style.Grow(1))
					a.button("replace-cancel", i18n.T("取消"), sbtnSecondary, false).OnClick(func() {
						r.open = false
					})
					a.button("replace-go", i18n.T("全部替换"), sbtnPrimary, len(hits) == 0).OnClick(func() {
						a.replaceEverywhere()
					})
				})
			})
		})
	})
}

// replaceRow is a document holding the text: its name, where it is, the
// count and the first match in its line; clicking opens it there.
func (a *App) replaceRow(hit search.Hit) {
	c := ui.Current()
	t := c.Theme()
	sp := a.state.Get(hit.Space)
	if sp == nil {
		return
	}
	row := ui.ButtonBase().Key("replace-hit:"+hit.Space+":"+hit.Path).Style(style.Padding(6, 10, 6, 10), style.Gap(10), style.Radius(8), style.Align(style.Center), style.Cursor(style.CursorPointer)).Label(i18n.T("打开 ") + vault.Title(hit.Path))
	row.Style(style.Hover(style.Background(hoverFill(t))))
	row.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Text(docName(vault.Title(hit.Path))).Style(style.FontSize(14), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
				ui.Text(placeHint(sp, hit.Path)).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
			})
			ui.RichText(func() {
				ui.Text(hit.Snippet[:hit.Match[0]])
				ui.Text(hit.Snippet[hit.Match[0]:hit.Match[1]]).Style(style.TextColor(style.Palette.Text), style.FontWeight(600), style.Background(searchMark(t)), style.Radius(3))
				ui.Text(hit.Snippet[hit.Match[1]:])
			}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.MinWidth(0))
		})
		ui.Textf(i18n.T("%d 处"), hit.Count).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.NoWrap(true))
	})
	row.OnClick(func() {
		a.replace.open = false
		a.openAtText(hit.Space, hit.Path, a.replace.find)
	})
}

// placeHint is where a document is, for a list: its space and folder.
func placeHint(sp *space.Space, rel string) string {
	if dir := path.Dir(rel); dir != "." {
		return sp.Name + " / " + dir
	}
	return sp.Name
}
