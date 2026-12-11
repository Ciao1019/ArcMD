package editor

import (
	"strings"

	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/egoist/mygo/ui"
)

// typeInlineCodeDelimiter handles a backtick committed at the caret. Both
// delimiters are typed by the writer, independently of bracket auto-pairing.
func (e *Editor) typeInlineCodeDelimiter(l document.Leaf, r *ui.TextInputRange, text string) bool {
	if e.mark != nil {
		// Replay only a preedit inserted at the original caret. A reconversion
		// or replacement of selected text still belongs to the input method.
		if !e.markAtCaret || r != nil && *r != *e.mark {
			return false
		}
		e.shiftPairs(*e.mark, 0)
		e.cancelComposition()
		e.pairRevision = e.Revision()
		l = e.LeafAt(e.Caret)
	} else if e.Anchor != e.Caret || r != nil && *r != e.Selection().Range {
		return false
	}

	raw := l.Block.Text()
	at := document.ByteOffset(raw, e.Caret-l.Start)
	lineStart := strings.LastIndexByte(raw[:at], '\n') + 1
	if e.tryLiveInlineMarkdown(l, raw, lineStart, at, text) {
		return true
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
