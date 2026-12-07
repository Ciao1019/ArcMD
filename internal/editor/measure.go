package editor

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// measureSpan uses the same theme defaults as Painter.RichText.
func measureSpan(p *ui.Painter, span ui.Span) (float32, float32) {
	t := p.Theme()
	l := ui.ShapeRichText([]ui.Span{span}, style.Of(style.Font(t.Font), style.FontSize(t.FontSize)), 0)
	return l.Width, l.Height
}
