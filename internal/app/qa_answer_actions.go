package app

import (
	"path"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Ciao1019/ArcMD/internal/agent"
	model "github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type qaAnswerActionState struct {
	copiedMDAt    time.Time
	copiedPlainAt time.Time
}

var (
	qaAnswerActionMu sync.Mutex
	qaAnswerActions  = map[*qaTurn]*qaAnswerActionState{}

	qaPlainLinkRe    = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	qaPlainWikiRe    = regexp.MustCompile(`\[\[([^\]|]+)(?:\|([^\]]+))?\]\]`)
	qaPlainHeadingRe = regexp.MustCompile(`(?m)^[ \t]{0,3}#{1,6}[ \t]+`)
	qaPlainQuoteRe   = regexp.MustCompile(`(?m)^[ \t]{0,3}>[ \t]?`)
	qaPlainFenceRe   = regexp.MustCompile("(?m)^[ \t]{0,3}(?:```+|~~~+).*$")
	qaPlainRuleRe    = regexp.MustCompile(`(?m)^[ \t]{0,3}(?:---+|\*\*\*+|___+)[ \t]*$`)
	qaPlainBoldRe    = regexp.MustCompile(`\*\*([^*]+)\*\*|__([^_]+)__`)
	qaPlainStrikeRe  = regexp.MustCompile(`~~([^~]+)~~`)
	qaPlainCodeRe    = regexp.MustCompile("`([^`]+)`")
	qaPlainMultiNLRe = regexp.MustCompile(`\n{3,}`)
)

func qaAnswerActionStateFor(turn *qaTurn) *qaAnswerActionState {
	qaAnswerActionMu.Lock()
	defer qaAnswerActionMu.Unlock()
	if st, ok := qaAnswerActions[turn]; ok {
		return st
	}
	if len(qaAnswerActions) >= 128 {
		clear(qaAnswerActions)
	}
	st := &qaAnswerActionState{}
	qaAnswerActions[turn] = st
	return st
}

// qaStripCitations removes ArcMD internal citation tags like [path#L12-L18]
// while cleaning horizontal whitespace directly preceding them.
func qaStripCitations(src string) string {
	cites := agent.Citations(src)
	if len(cites) == 0 {
		return src
	}
	var sb strings.Builder
	sb.Grow(len(src))
	pos := 0
	for _, ci := range cites {
		if ci.Start > pos {
			seg := src[pos:ci.Start]
			seg = strings.TrimRight(seg, " \t")
			sb.WriteString(seg)
		}
		pos = ci.End
	}
	if pos < len(src) {
		sb.WriteString(src[pos:])
	}
	return strings.TrimSpace(sb.String())
}

// qaAnswerCleanMarkdown prepares an assistant reply for insertion into or saving
// as a Markdown note by stripping internal citation brackets and normalizing line endings.
func qaAnswerCleanMarkdown(answer string) string {
	norm := strings.ReplaceAll(strings.ReplaceAll(answer, "\r\n", "\n"), "\r", "\n")
	return strings.TrimSpace(qaStripCitations(norm))
}

// qaAnswerPlainText converts an assistant Markdown reply into clean plain text
// for pasting into external apps.
func qaAnswerPlainText(answer string) string {
	s := qaAnswerCleanMarkdown(answer)
	if s == "" {
		return ""
	}
	s = qaPlainFenceRe.ReplaceAllString(s, "")
	s = qaPlainRuleRe.ReplaceAllString(s, "")
	s = qaPlainHeadingRe.ReplaceAllString(s, "")
	s = qaPlainQuoteRe.ReplaceAllString(s, "")
	s = qaPlainLinkRe.ReplaceAllString(s, "$1")
	s = qaPlainWikiRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := qaPlainWikiRe.FindStringSubmatch(m)
		if len(sub) >= 3 && strings.TrimSpace(sub[2]) != "" {
			return strings.TrimSpace(sub[2])
		}
		if len(sub) >= 2 {
			return strings.TrimSpace(sub[1])
		}
		return m
	})
	s = qaPlainBoldRe.ReplaceAllString(s, "$1$2")
	s = qaPlainStrikeRe.ReplaceAllString(s, "$1")
	s = qaPlainCodeRe.ReplaceAllString(s, "$1")
	s = strings.ReplaceAll(s, "<br/>", "\n")
	s = strings.ReplaceAll(s, "<br />", "\n")
	s = strings.ReplaceAll(s, "<br>", "\n")
	s = qaPlainMultiNLRe.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

func qaAnswerSuggestedTitle(turn *qaTurn) string {
	if turn != nil {
		for _, line := range strings.Split(strings.ReplaceAll(turn.answer, "\r\n", "\n"), "\n") {
			t := strings.TrimSpace(line)
			if strings.HasPrefix(t, "#") {
				title := strings.TrimSpace(strings.TrimLeft(t, "#"))
				title = sanitizeQAFilename(title)
				if title != "" {
					return title
				}
			}
		}
		if q := sanitizeQAFilename(agent.CleanSummaryText(turn.question, 40)); q != "" {
			return q
		}
	}
	return i18n.T("AI 回答")
}

func sanitizeQAFilename(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	replacer := strings.NewReplacer(
		"/", " ", "\\", " ", ":", " ", "*", " ", "?", " ",
		"\"", "", "<", "", ">", "", "|", " ", "\n", " ", "\r", " ", "\t", " ",
	)
	s = strings.Join(strings.Fields(replacer.Replace(s)), " ")
	s = strings.Trim(s, ". ")
	if utf8.RuneCountInString(s) > 48 {
		runes := []rune(s)
		s = strings.TrimSpace(string(runes[:48]))
	}
	return s
}

func (a *App) canInsertQAIntoDoc() bool {
	return a.canInsertMermaidIntoDoc()
}

func (a *App) canSaveQAAsDoc(spaceID string) bool {
	if a == nil || a.state == nil {
		return false
	}
	sp := a.state.Get(spaceID)
	if sp == nil {
		sp = a.state.ActiveSpace()
	}
	return sp != nil && !sp.IsExternal()
}

// insertQAAnswerIntoCurrentDoc parses the assistant Markdown reply and inserts
// it into the currently open Markdown document as a single undoable edit.
func (a *App) insertQAAnswerIntoCurrentDoc(answer string) bool {
	if a == nil {
		return false
	}
	d := a.currentMarkdownDoc()
	if d == nil {
		a.notify(i18n.T("请先打开一篇 Markdown 文档"))
		return false
	}
	if d.ed.ReadOnly {
		a.notify(i18n.T("当前文档处于只读模式"))
		return false
	}
	cleaned := qaAnswerCleanMarkdown(answer)
	if cleaned == "" {
		return false
	}
	if d.source {
		d.syncSourceToModel()
	}
	d.ed.UnmarkText()
	d.ed.InsertMarkdownBlocks(cleaned)
	if d.source {
		d.refreshSourceFromModel()
	}
	a.notify(i18n.T("已插入到当前文档"))
	return true
}

// insertQACodeIntoCurrentDoc inserts a fenced code block into the currently
// open Markdown document as a single undoable edit.
func (a *App) insertQACodeIntoCurrentDoc(lang, codeSrc string) bool {
	if a == nil {
		return false
	}
	d := a.currentMarkdownDoc()
	if d == nil {
		a.notify(i18n.T("请先打开一篇 Markdown 文档"))
		return false
	}
	if d.ed.ReadOnly {
		a.notify(i18n.T("当前文档处于只读模式"))
		return false
	}
	code := strings.TrimRight(strings.ReplaceAll(strings.ReplaceAll(codeSrc, "\r\n", "\n"), "\r", "\n"), "\n")
	if strings.TrimSpace(code) == "" {
		return false
	}
	if d.source {
		d.syncSourceToModel()
	}
	d.ed.UnmarkText()

	block := model.NewBlock("code", code)
	block.Language = strings.TrimSpace(lang)

	if d.ed.Anchor > d.ed.Caret {
		leaf := d.ed.Engine.LeafAt(d.ed.Anchor)
		idx := len(d.ed.Doc.Blocks)
		for i, blk := range d.ed.Doc.Blocks {
			if blk.ID == leaf.Owner {
				idx = i + 1
				break
			}
		}
		d.ed.Engine.InsertAt(idx, block)
	} else {
		d.ed.Engine.Insert(block)
	}

	d.ed.RevealBlock(block.ID)
	if d.source {
		d.refreshSourceFromModel()
	}
	a.notify(i18n.T("已插入到当前文档"))
	return true
}

// saveQAAnswerAsNewDoc writes the assistant reply to a new Markdown document
// inside the active space (preferring the current document's folder) and opens it.
func (a *App) saveQAAnswerAsNewDoc(spaceID string, turn *qaTurn) (string, bool) {
	if a == nil || a.state == nil || turn == nil {
		return "", false
	}
	sp := a.state.Get(spaceID)
	if sp == nil {
		sp = a.state.ActiveSpace()
	}
	if sp == nil {
		return "", false
	}
	if sp.IsExternal() {
		a.notify(i18n.T("请在普通空间中另存为新文档。"))
		return "", false
	}
	cleaned := qaAnswerCleanMarkdown(turn.answer)
	if cleaned == "" {
		return "", false
	}
	if !a.flush() {
		return "", false
	}
	dir := ""
	if a.doc != nil && a.doc.space != nil && a.doc.space.ID == sp.ID && a.doc.rel != "" {
		if d := path.Dir(a.doc.rel); d != "." && d != "/" {
			dir = d
		}
	}
	title := qaAnswerSuggestedTitle(turn)
	rel, err := vault.CreateFile(sp.Root, dir, title, ".md", cleaned+"\n")
	if err != nil {
		a.notify(i18n.T("保存新文档失败：%v"), err)
		return "", false
	}
	a.clearPicks("")
	a.refreshTree()
	if active := a.state.ActiveSpace(); active != nil && active.ID == sp.ID {
		a.open(rel)
	} else {
		a.openAnywhere(sp.ID, rel)
	}
	a.refreshSearch()
	a.notify(i18n.T("已存为新文档：%s"), vault.Title(rel))
	return rel, true
}

func (a *App) qaAnswerActionBar(spaceID string, s *qaSession, turn *qaTurn) {
	if turn == nil {
		return
	}
	c := ui.Current()
	t := c.Theme()
	pg := qaCodePage(t)
	st := qaAnswerActionStateFor(turn)
	changed := ui.NewSignal(0)
	refresh := func() { changed.Set(changed.Peek() + 1) }

	hasAnswer := strings.TrimSpace(turn.answer) != ""
	isLast := s != nil && len(s.turns) > 0 && s.turns[len(s.turns)-1] == turn

	ui.DynamicOn(func() struct {
		tick    int
		model   uint64
		running bool
	} {
		running := s != nil && s.running()
		return struct {
			tick    int
			model   uint64
			running bool
		}{changed.Get(), a.watchModel(), running}
	}, func(v struct {
		tick    int
		model   uint64
		running bool
	}) {
		const copyFeedbackDur = 1500 * time.Millisecond
		now := c.Now()
		waitMD := st.copiedMDAt.Add(copyFeedbackDur).Sub(now)
		copiedMD := !st.copiedMDAt.IsZero() && waitMD > 0
		if copiedMD {
			ui.OnCleanup(c.After(waitMD, refresh))
		}
		waitPlain := st.copiedPlainAt.Add(copyFeedbackDur).Sub(now)
		copiedPlain := !st.copiedPlainAt.IsZero() && waitPlain > 0
		if copiedPlain {
			ui.OnCleanup(c.After(waitPlain, refresh))
		}

		ui.Row().Key("qa-answer-actions").Style(
			style.Gap(5),
			style.Padding(2, 0, 2, 0),
			style.Align(style.Center),
			style.Wrap(true),
		).Children(func() {
			if hasAnswer {
				mdIcon, mdLabel := iconCopy, i18n.T("复制")
				if copiedMD {
					mdIcon, mdLabel = iconCheck, i18n.T("已复制")
				}
				qaAnswerActionButton("copy-md", mdIcon, mdLabel, i18n.T("复制完整 Markdown 回答"), pg, copiedMD, false).OnClick(func() {
					c.WriteClipboard(turn.answer)
					st.copiedMDAt = c.Now()
					refresh()
				})

				plainIcon, plainLabel := iconClipboard, i18n.T("纯文本")
				if copiedPlain {
					plainIcon, plainLabel = iconCheck, i18n.T("已复制")
				}
				qaAnswerActionButton("copy-plain", plainIcon, plainLabel, i18n.T("复制为纯文本"), pg, copiedPlain, false).OnClick(func() {
					c.WriteClipboard(qaAnswerPlainText(turn.answer))
					st.copiedPlainAt = c.Now()
					refresh()
				})

				canInsert := a.canInsertQAIntoDoc()
				insertTip := i18n.T("插入到当前打开的 Markdown 文档")
				if !canInsert {
					insertTip = i18n.T("请先打开一篇 Markdown 文档")
				}
				qaAnswerActionButton("insert-doc", iconFilePlus, i18n.T("插入正文"), insertTip, pg, false, !canInsert).OnClick(func() {
					a.insertQAAnswerIntoCurrentDoc(turn.answer)
				})

				canSave := a.canSaveQAAsDoc(spaceID)
				saveTip := i18n.T("将回答保存为新的 Markdown 文档")
				if !canSave {
					saveTip = i18n.T("请在普通空间中另存为新文档。")
				}
				qaAnswerActionButton("save-doc", iconFile, i18n.T("存为文档"), saveTip, pg, false, !canSave).OnClick(func() {
					a.saveQAAnswerAsNewDoc(spaceID, turn)
				})
			}

			if isLast && !v.running {
				qaAnswerActionButton("retry-turn", iconRefresh, i18n.T("重新生成"), i18n.T("重新生成本轮回答"), pg, false, false).OnClick(func() {
					a.retryQA(spaceID, turn)
				})
			}
		})
	})
}

func qaAnswerActionButton(key string, icon *ui.SVG, label, tooltip string, pg editor.Page, copied, muted bool) ui.Element {
	btn := ui.Row().Key(key).Style(
		style.Radius(6),
		style.Padding(3, 7),
		style.Gap(4),
		style.Align(style.Center),
		style.Cursor(style.CursorPointer),
	).Focusable().Role(ui.RoleButton).Label(label).Tooltip(tooltip)

	if copied {
		btn.Style(style.Background(pg.CodeCard.CopiedFill))
		btn.Children(func() {
			ui.Icon(icon).Style(style.FontSize(11.5), style.TextColor(pg.CodeCard.CopiedInk), style.NoShrink(true))
			ui.Text(label).Style(style.FontSize(11.5), style.FontWeight(500), style.TextColor(pg.CodeCard.CopiedInk), style.NoWrap(true))
		})
		return btn
	}

	ink := style.Palette.TextMuted
	if !muted {
		btn.Style(style.Hover(style.Background(style.Palette.Text.Alpha(0.06)), style.TextColor(style.Palette.Text)))
	} else {
		btn.Style(ui.LiveOpacity(0.55))
	}
	btn.Children(func() {
		ui.Icon(icon).Style(style.FontSize(11.5), style.TextColor(ink), style.NoShrink(true))
		ui.Text(label).Style(style.FontSize(11.5), style.FontWeight(500), style.TextColor(ink), style.NoWrap(true))
	})
	return btn
}
