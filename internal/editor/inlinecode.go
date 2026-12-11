package editor

import (
	"strings"

	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/egoist/mygo/ui"
)

// typeInlineCodeDelimiter handles a backtick committed at the caret. Both
// delimiters are typed by the writer, independently of bracket auto-pairing.
func (e *Editor) typeInlineCodeDelimiter(r *ui.TextInputRange, text string) bool {
	if e.mark != nil {
		// Replay only a preedit inserted at the original caret. A reconversion
		// or replacement of selected text still belongs to the input method.
		if !e.markAtCaret || r != nil && *r != *e.mark {
			return false
		}
		e.shiftPairs(*e.mark, 0)
		e.cancelComposition()
		e.pairRevision = e.Revision()
	} else if e.Anchor != e.Caret || r != nil && *r != e.Selection().Range {
		return false
	}

	l := e.LeafAt(e.Caret)
	cur := e.CurrentStyle()
	raw := l.Block.Text()
	at := document.ByteOffset(raw, e.Caret-l.Start)
	before := raw[:at]
	if !literalBlock(l.Block.Kind) && !cur.Kbd && cur.Link == "" &&
		!e.inInlineMathAt(e.Caret) && !e.inImageDestination(e.Caret, e.Caret) &&
		!strings.HasSuffix(before, `\`) {
		if cur.Code && text == "`" {
			e.splitInlineCode(l, raw, at, cur)
			return true
		}
		lineStart := strings.LastIndexByte(before, '\n') + 1
		if !cur.Code && e.tryLiveInlineMarkdown(l, raw, lineStart, at, text) {
			return true
		}
		// The right half of a split already has an opening delimiter. Accept
		// it when the writer types backticks on both sides of a separator.
		if text == "`" && !cur.Code && !strings.HasSuffix(before, "`") && !inOpenHTMLComment(before) {
			if next := runStyleAfter(l, e.Caret); next.Code && !next.Kbd && next.Link == "" {
				e.Engine.Typing, e.Engine.Explicit = next, true
				e.smartBack = smartRollback{}
				return true
			}
		}
	}
	e.smartBack = smartRollback{}
	e.shiftPairs(e.Selection().Range, document.Len(text))
	e.Buffer.ReplaceText(nil, text)
	e.pairRevision = e.Revision()
	return true
}

// inUnclosedInlineCode keeps smart punctuation and brackets literal while
// the writer is entering the contents of a code span.
func inUnclosedInlineCode(l document.Leaf, pos int) bool {
	raw := l.Block.Text()
	before := raw[:document.ByteOffset(raw, pos-l.Start)]
	if !strings.Contains(before, "`") {
		return false
	}
	// A delimiter in an existing code span or across a line break cannot open
	// another span here. Offsets in this scan are UTF-8 bytes.
	start := max(0, strings.LastIndexAny(before, "\n\u2028"))
	at := 0
	for _, run := range l.Block.Runs {
		if at >= len(before) {
			break
		}
		at += len(run.Text)
		if run.Style.Code || run.Style.Kbd || run.Style.Link != "" || run.IsImage() {
			start = max(start, min(at, len(before)))
		}
	}
	for i := start; i < len(before); {
		switch before[i] {
		case '\\':
			i++
			if i < len(before) && isMarkdownASCIIPunct(before[i]) {
				i++
			}
		case '`':
			end, closed := scanMarkdownBackticks(before, i)
			if !closed && end == i+1 {
				return !inOpenHTMLComment(before[:i]) && !inURLToken(before[start:i])
			}
			i = end
		default:
			i++
		}
	}
	return false
}

// splitInlineCode leaves the caret in prose between the two halves. If a
// separator is already there, it becomes the gap without adding any text.
func (e *Editor) splitInlineCode(l document.Leaf, raw string, at int, typing document.Style) {
	isSeparator := func(r rune) bool {
		return strings.ContainsRune(" \t,;，；、", r)
	}
	left := strings.TrimRightFunc(raw[:at], isSeparator)
	right := strings.TrimLeftFunc(raw[at:], isSeparator)
	a, z := document.Len(left), l.End-l.Start-document.Len(right)
	typing.Code = false
	e.smartBack = smartRollback{}
	if a < z && a > 0 && z < l.End-l.Start &&
		runStyleAfter(l, l.Start+a-1).Code && runStyleAfter(l, l.Start+z).Code {
		runs := l.Block.Runs
		middle := document.SliceRuns(runs, a, z)
		for i := range middle {
			if middle[i].Style.Kbd || middle[i].Style.Link != "" {
				e.Engine.Typing, e.Engine.Explicit = typing, true
				return
			}
			middle[i].Style.Code = false
		}
		runs = append(append(document.SliceRuns(runs, 0, a), middle...), document.SliceRuns(runs, z, l.End-l.Start)...)
		e.Engine.ReplaceBlockRuns(l.Block.ID, runs, e.Caret, e.Caret, typing, true)
		e.sync()
		e.pairRevision = e.Revision()
		return
	}
	e.Engine.Typing, e.Engine.Explicit = typing, true
}
