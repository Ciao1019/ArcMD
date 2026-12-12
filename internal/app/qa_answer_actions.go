package app

import (
	"path"
	"regexp"
	"strings"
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

var (
	qaPlainLinkRe    = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	qaPlainWikiRe    = regexp.MustCompile(`\[\[([^\]|]+)(?:\|([^\]]+))?\]\]`)
	qaPlainHeadingRe = regexp.MustCompile(`(?m)^[ \t]{0,3}#{1,6}[ \t]+`)
	qaPlainQuoteRe   = regexp.MustCompile(`(?m)^[ \t]{0,3}>[ \t]?`)
	qaPlainRuleRe    = regexp.MustCompile(`(?m)^[ \t]{0,3}(?:---+|\*\*\*+|___+)[ \t]*$`)
	qaPlainBoldRe    = regexp.MustCompile(`\*\*([^*]+)\*\*|__([^_]+)__`)
	qaPlainStrikeRe  = regexp.MustCompile(`~~([^~]+)~~`)
	qaPlainBreakRe   = regexp.MustCompile(`(?i)<br\s*/?>`)
	qaPlainMultiNLRe = regexp.MustCompile(`\n{3,}`)
)

type qaMarkdownSegment struct {
	codeBlock bool
	text      string
}

func splitQAMarkdownFences(src string) []qaMarkdownSegment {
	lines := strings.Split(src, "\n")
	var segs []qaMarkdownSegment
	var buf []string
	inFence := false
	var fenceCh byte
	fenceLen := 0

	flush := func(isCode bool) {
		if len(buf) == 0 {
			return
		}
		segs = append(segs, qaMarkdownSegment{codeBlock: isCode, text: strings.Join(buf, "\n")})
		buf = buf[:0]
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(strings.TrimLeft(line, " \t>"))
		if !inFence {
			if ch, n, ok := qaAnswerFenceOpen(trimmed); ok {
				flush(false)
				inFence, fenceCh, fenceLen = true, ch, n
				buf = append(buf, line)
				continue
			}
			buf = append(buf, line)
		} else {
			buf = append(buf, line)
			if qaAnswerFenceClose(trimmed, fenceCh, fenceLen) {
				flush(true)
				inFence = false
			}
		}
	}
	flush(inFence)
	return segs
}

func qaAnswerFenceOpen(trimmed string) (byte, int, bool) {
	if len(trimmed) < 3 || (trimmed[0] != '`' && trimmed[0] != '~') {
		return 0, 0, false
	}
	ch := trimmed[0]
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, false
	}
	if ch == '`' && strings.Contains(trimmed[n:], "`") {
		return 0, 0, false
	}
	return ch, n, true
}

func qaAnswerFenceClose(trimmed string, ch byte, minLen int) bool {
	if len(trimmed) < minLen || trimmed[0] != ch {
		return false
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	return n >= minLen && strings.TrimSpace(trimmed[n:]) == ""
}

// findMatchingBackticks finds the closing run of backticks matching exactLen
// (not adjacent to additional backticks) per CommonMark code span rules.
func findMatchingBackticks(s string, exactLen int) int {
	for i := 0; i < len(s); {
		if s[i] != '`' {
			i++
			continue
		}
		j := i
		for j < len(s) && s[j] == '`' {
			j++
		}
		if j-i == exactLen {
			return i
		}
		i = j
	}
	return -1
}

// walkQAInlineCode scans CommonMark inline code spans in prose, invoking
// onProse for regular text and onCode with the raw span and decoded content.
func walkQAInlineCode(prose string, onProse func(string), onCode func(raw, inner string)) {
	pos := 0
	for pos < len(prose) {
		tick := strings.IndexByte(prose[pos:], '`')
		if tick < 0 {
			onProse(prose[pos:])
			break
		}
		absTick := pos + tick
		if absTick > pos {
			onProse(prose[pos:absTick])
		}
		endTick := absTick
		for endTick < len(prose) && prose[endTick] == '`' {
			endTick++
		}
		delimLen := endTick - absTick
		closeRel := findMatchingBackticks(prose[endTick:], delimLen)
		if closeRel < 0 {
			onProse(prose[absTick:endTick])
			pos = endTick
			continue
		}
		spanEnd := endTick + closeRel + delimLen
		inner := prose[endTick : endTick+closeRel]
		if len(inner) >= 2 && inner[0] == ' ' && inner[len(inner)-1] == ' ' && strings.TrimSpace(inner) != "" {
			inner = inner[1 : len(inner)-1]
		}
		onCode(prose[absTick:spanEnd], inner)
		pos = spanEnd
	}
}

// stripCitationsOutsideInlineCode removes [path#L12] citations from prose while
// leaving inline `code` spans untouched.
func stripCitationsOutsideInlineCode(prose string) string {
	var out strings.Builder
	out.Grow(len(prose))
	walkQAInlineCode(prose, func(seg string) {
		out.WriteString(stripCitationsRaw(seg))
	}, func(raw, _ string) {
		out.WriteString(raw)
	})
	return out.String()
}

func stripCitationsRaw(src string) string {
	cites := agent.Citations(src)
	if len(cites) == 0 {
		return src
	}
	var sb strings.Builder
	sb.Grow(len(src))
	pos := 0
	for _, ci := range cites {
		if ci.Start > pos {
			seg := strings.TrimRight(src[pos:ci.Start], " \t")
			sb.WriteString(seg)
		}
		pos = ci.End
	}
	if pos < len(src) {
		sb.WriteString(src[pos:])
	}
	return sb.String()
}

// qaStripCitations removes ArcMD internal citation tags like [path#L12-L18]
// from prose while strictly preserving fenced code blocks and inline code spans.
func qaStripCitations(src string) string {
	segs := splitQAMarkdownFences(src)
	if len(segs) == 0 {
		return ""
	}
	parts := make([]string, 0, len(segs))
	for _, seg := range segs {
		if seg.codeBlock {
			parts = append(parts, seg.text)
		} else {
			parts = append(parts, stripCitationsOutsideInlineCode(seg.text))
		}
	}
	return strings.TrimSpace(strings.Join(parts, "\n"))
}

// qaAnswerCleanMarkdown prepares an assistant reply for insertion into or saving
// as a Markdown note by stripping internal citation brackets from prose and
// normalizing line endings while keeping code intact.
func qaAnswerCleanMarkdown(answer string) string {
	norm := strings.ReplaceAll(strings.ReplaceAll(answer, "\r\n", "\n"), "\r", "\n")
	return strings.TrimSpace(qaStripCitations(norm))
}

func qaPlainTextSegment(s string) string {
	s = stripCitationsRaw(s)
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
	s = qaPlainBreakRe.ReplaceAllString(s, "\n")
	return s
}

func qaPlainProse(prose string) string {
	var out strings.Builder
	out.Grow(len(prose))
	walkQAInlineCode(prose, func(seg string) {
		out.WriteString(qaPlainTextSegment(seg))
	}, func(_, inner string) {
		out.WriteString(inner)
	})
	return qaPlainMultiNLRe.ReplaceAllString(out.String(), "\n\n")
}

func stripFenceDelimiters(codeBlock string) string {
	lines := strings.Split(codeBlock, "\n")
	if len(lines) == 0 {
		return ""
	}
	start := 0
	fenceCh, fenceLen, hasOpen := qaAnswerFenceOpen(strings.TrimSpace(strings.TrimLeft(lines[0], " \t>")))
	if hasOpen {
		start = 1
	}
	end := len(lines)
	if hasOpen && end > start {
		last := strings.TrimSpace(strings.TrimLeft(lines[end-1], " \t>"))
		if qaAnswerFenceClose(last, fenceCh, fenceLen) {
			end--
		}
	}
	return strings.Join(lines[start:end], "\n")
}

// qaAnswerPlainText converts an assistant Markdown reply into clean plain text
// while keeping fenced code blocks and inline code spans verbatim.
func qaAnswerPlainText(answer string) string {
	norm := strings.ReplaceAll(strings.ReplaceAll(answer, "\r\n", "\n"), "\r", "\n")
	if strings.TrimSpace(norm) == "" {
		return ""
	}
	segs := splitQAMarkdownFences(norm)
	parts := make([]string, 0, len(segs))
	for _, seg := range segs {
		if seg.codeBlock {
			parts = append(parts, stripFenceDelimiters(seg.text))
		} else {
			parts = append(parts, qaPlainProse(seg.text))
		}
	}
	return strings.Trim(strings.Join(parts, "\n"), "\n")
}

func qaAnswerSuggestedTitle(turn *qaTurn) string {
	if turn != nil {
		norm := strings.ReplaceAll(strings.ReplaceAll(turn.answer, "\r\n", "\n"), "\r", "\n")
		for _, seg := range splitQAMarkdownFences(norm) {
			if seg.codeBlock {
				continue
			}
			for _, line := range strings.Split(seg.text, "\n") {
				if !qaPlainHeadingRe.MatchString(line) {
					continue
				}
				rawHeading := qaPlainHeadingRe.ReplaceAllString(line, "")
				title := sanitizeQAFilename(qaPlainProse(rawHeading))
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

func (a *App) qaInsertDisabledReason() string {
	d := a.currentMarkdownDoc()
	if d == nil {
		return i18n.T("请先打开一篇 Markdown 文档")
	}
	if d.ed.ReadOnly {
		return i18n.T("当前文档处于只读模式")
	}
	return ""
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

func qaCodeFenceForSnippet(lang, code string) string {
	fence := "```"
	for strings.Contains(code, fence) {
		fence += "`"
	}
	return fence + strings.TrimSpace(lang) + "\n" + code + "\n" + fence
}

// qaFormatSourceInsertion pads snippet with blank lines when inserted inside an
// existing line so fenced blocks and headings stay structurally valid Markdown.
func qaFormatSourceInsertion(text string, start, end int, snippet string) string {
	runes := []rune(text)
	maxR := len(runes)
	if start > end {
		start, end = end, start
	}
	start = min(max(start, 0), maxR)
	end = min(max(end, start), maxR)
	ins := snippet
	if start > 0 && runes[start-1] != '\n' {
		ins = "\n\n" + ins
	}
	if end < maxR && runes[end] != '\n' {
		ins = ins + "\n\n"
	}
	return ins
}

// insertSnippetIntoSource inserts raw Markdown directly at the active source
// editor caret/selection, preserving original Markdown formatting and the
// native source undo stack when the source text area is mounted.
func (a *App) insertSnippetIntoSource(d *document, snippet string) (committed bool, queued bool) {
	if d == nil || !d.source || d.ed == nil || d.ed.ReadOnly || snippet == "" {
		return false, false
	}
	if !d.sourceInit {
		d.refreshSourceFromModel()
	}
	if d.sourceLiveTA {
		d.sourceInsertions = append(d.sourceInsertions, snippet)
		d.sourceFocusPending = true
		a.modelChanged()
		return true, true
	}
	runes := []rune(d.preview)
	maxR := len(runes)
	start, end := d.sourceSelStart, d.sourceSelEnd
	if start > end {
		start, end = end, start
	}
	if start == 0 && end == 0 && d.sourceCaret > 0 {
		start, end = d.sourceCaret, d.sourceCaret
	}
	start = min(max(start, 0), maxR)
	end = min(max(end, start), maxR)

	ins := qaFormatSourceInsertion(d.preview, start, end, snippet)
	insRunes := []rune(ins)
	next := make([]rune, 0, len(runes)-(end-start)+len(insRunes))
	next = append(next, runes[:start]...)
	next = append(next, insRunes...)
	next = append(next, runes[end:]...)
	d.preview = string(next)
	caret := start + len(insRunes)
	d.sourceCaret = caret
	d.sourceSelStart, d.sourceSelEnd = caret, caret
	d.noteSourceText()
	a.modelChanged()
	return true, false
}

// insertQAAnswerIntoCurrentDoc parses the assistant Markdown reply and inserts
// it into the currently open Markdown document as a single undoable edit.
// In Markdown source mode, it inserts directly at the source caret/selection.
func (a *App) insertQAAnswerIntoCurrentDoc(answer string) bool {
	if a == nil {
		return false
	}
	d := a.currentMarkdownDoc()
	if d == nil {
		a.notify("请先打开一篇 Markdown 文档")
		return false
	}
	if d.ed.ReadOnly {
		a.notify("当前文档处于只读模式")
		return false
	}
	cleaned := qaAnswerCleanMarkdown(answer)
	if cleaned == "" {
		return false
	}
	if d.source {
		ok, queued := a.insertSnippetIntoSource(d, cleaned)
		if ok && !queued {
			a.notify("已插入到当前文档")
		}
		return ok
	}
	d.ed.UnmarkText()
	d.ed.InsertMarkdownBlocks(cleaned)
	a.notify("已插入到当前文档")
	return true
}

// insertQACodeIntoCurrentDoc inserts a fenced code block into the currently
// open Markdown document as a single undoable edit.
// In Markdown source mode, it inserts a fenced block at the source caret/selection.
func (a *App) insertQACodeIntoCurrentDoc(lang, codeSrc string) bool {
	if a == nil {
		return false
	}
	d := a.currentMarkdownDoc()
	if d == nil {
		a.notify("请先打开一篇 Markdown 文档")
		return false
	}
	if d.ed.ReadOnly {
		a.notify("当前文档处于只读模式")
		return false
	}
	code := strings.TrimRight(strings.ReplaceAll(strings.ReplaceAll(codeSrc, "\r\n", "\n"), "\r", "\n"), "\n")
	if strings.TrimSpace(code) == "" {
		return false
	}
	if d.source {
		fenced := qaCodeFenceForSnippet(lang, code)
		ok, queued := a.insertSnippetIntoSource(d, fenced)
		if ok && !queued {
			a.notify("已插入到当前文档")
		}
		return ok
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
	a.notify("已插入到当前文档")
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
		a.notify("请在普通空间中另存为新文档。")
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
		a.notify("保存新文档失败：%v", err)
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
	a.notify("已存为新文档：%s", vault.Title(rel))
	return rel, true
}

func (a *App) qaAnswerActionBar(spaceID string, s *qaSession, turn *qaTurn) {
	if turn == nil {
		return
	}
	c := ui.Current()
	t := c.Theme()
	pg := qaCodePage(t)
	changed := ui.NewSignal(0)
	refresh := func() { changed.Set(changed.Peek() + 1) }

	type barState struct {
		tick         int
		running      bool
		isLast       bool
		hasAnswer    bool
		insertReason string
		canSave      bool
	}

	ui.DynamicOn(func() barState {
		a.watchModel()
		running := s != nil && s.running()
		isLast := s != nil && len(s.turns) > 0 && s.turns[len(s.turns)-1] == turn
		return barState{
			tick:         changed.Get(),
			running:      running,
			isLast:       isLast,
			hasAnswer:    strings.TrimSpace(turn.answer) != "",
			insertReason: a.qaInsertDisabledReason(),
			canSave:      a.canSaveQAAsDoc(spaceID),
		}
	}, func(v barState) {
		showRegenerate := v.isLast && !v.running
		if !v.hasAnswer && !showRegenerate {
			return
		}
		const copyFeedbackDur = 1500 * time.Millisecond
		now := c.Now()
		waitMD := turn.copiedMDAt.Add(copyFeedbackDur).Sub(now)
		copiedMD := !turn.copiedMDAt.IsZero() && waitMD > 0
		if copiedMD {
			ui.OnCleanup(c.After(waitMD, refresh))
		}
		waitPlain := turn.copiedPlainAt.Add(copyFeedbackDur).Sub(now)
		copiedPlain := !turn.copiedPlainAt.IsZero() && waitPlain > 0
		if copiedPlain {
			ui.OnCleanup(c.After(waitPlain, refresh))
		}

		ui.Row().Key("qa-answer-actions").Style(
			style.Gap(5),
			style.Padding(2, 0, 2, 0),
			style.Align(style.Center),
			style.Wrap(true),
		).Children(func() {
			if v.hasAnswer {
				mdIcon, mdLabel := iconCopy, i18n.T("复制")
				if copiedMD {
					mdIcon, mdLabel = iconCheck, i18n.T("已复制")
				}
				qaAnswerActionButton("copy-md", mdIcon, mdLabel, i18n.T("复制完整 Markdown 回答"), pg, copiedMD, false, func() {
					c.WriteClipboard(turn.answer)
					turn.copiedMDAt = c.Now()
					refresh()
				})

				plainIcon, plainLabel := iconClipboard, i18n.T("纯文本")
				if copiedPlain {
					plainIcon, plainLabel = iconCheck, i18n.T("已复制")
				}
				qaAnswerActionButton("copy-plain", plainIcon, plainLabel, i18n.T("复制为纯文本"), pg, copiedPlain, false, func() {
					c.WriteClipboard(qaAnswerPlainText(turn.answer))
					turn.copiedPlainAt = c.Now()
					refresh()
				})

				canInsert := v.insertReason == ""
				insertTip := i18n.T("插入到当前打开的 Markdown 文档")
				if !canInsert {
					insertTip = v.insertReason
				}
				qaAnswerActionButton("insert-doc", iconFilePlus, i18n.T("插入正文"), insertTip, pg, false, !canInsert, func() {
					a.insertQAAnswerIntoCurrentDoc(turn.answer)
				})

				saveTip := i18n.T("将回答保存为新的 Markdown 文档")
				if !v.canSave {
					saveTip = i18n.T("请在普通空间中另存为新文档。")
				}
				qaAnswerActionButton("save-doc", iconFile, i18n.T("存为文档"), saveTip, pg, false, !v.canSave, func() {
					a.saveQAAnswerAsNewDoc(spaceID, turn)
				})
			}

			if showRegenerate {
				qaAnswerActionButton("retry-turn", iconRefresh, i18n.T("重新生成"), i18n.T("重新生成本轮回答"), pg, false, false, func() {
					a.regenerateQA(spaceID, turn)
				})
			}
		})
	})
}

func qaAnswerActionButton(key string, icon *ui.SVG, label, tooltip string, pg editor.Page, copied, disabled bool, onClick func()) ui.Element {
	btn := ui.Row().Key(key).Style(
		style.Radius(6),
		style.Padding(3, 7),
		style.Gap(4),
		style.Align(style.Center),
	).Role(ui.RoleButton).Label(label).Tooltip(tooltip)

	if copied {
		btn.Focusable().Style(style.Cursor(style.CursorPointer), style.Background(pg.CodeCard.CopiedFill))
		if onClick != nil {
			btn.OnClick(onClick)
		}
		btn.Children(func() {
			ui.Icon(icon).Style(style.FontSize(11.5), style.TextColor(pg.CodeCard.CopiedInk), style.NoShrink(true))
			ui.Text(label).Style(style.FontSize(11.5), style.FontWeight(500), style.TextColor(pg.CodeCard.CopiedInk), style.NoWrap(true))
		})
		return btn
	}

	ink := style.Palette.TextMuted
	if disabled {
		btn.Disabled(true).Style(ui.LiveOpacity(0.5))
	} else {
		btn.Focusable().Style(style.Cursor(style.CursorPointer), style.Hover(style.Background(style.Palette.Text.Alpha(0.06)), style.TextColor(style.Palette.Text)))
		if onClick != nil {
			btn.OnClick(onClick)
		}
	}
	btn.Children(func() {
		ui.Icon(icon).Style(style.FontSize(11.5), style.TextColor(ink), style.NoShrink(true))
		ui.Text(label).Style(style.FontSize(11.5), style.FontWeight(500), style.TextColor(ink), style.NoWrap(true))
	})
	return btn
}
