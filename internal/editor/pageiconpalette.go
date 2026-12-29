package editor

import (
	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// PageIconPicker keeps a command-bar preview independent of header layout
// and scroll position. It belongs only to the document that opened it.
type PageIconPicker struct {
	editor *Editor
	doc    *document.Document
	state  emojiPickerState
}

// NewPageIconPicker starts an independent preview for the command bar.
func (e *Editor) NewPageIconPicker() *PageIconPicker {
	return &PageIconPicker{e, e.Doc, newEmojiPickerState(e.Doc.Icon)}
}

// Active reports whether the original document can still receive the choice.
func (p *PageIconPicker) Active(e *Editor) bool {
	return p.editor == e && e.Doc == p.doc && !e.ReadOnly && e.mount != nil
}

// Commit applies the preview only to the still-active editor.
func (p *PageIconPicker) Commit(e *Editor) {
	if p.Active(e) {
		p.editor.commitPageIcon(p.state.glyph.Peek())
	}
}

// View renders the picker inside the existing command dialog.
func (p *PageIconPicker) View(finish func(bool)) {
	if !p.Active(p.editor) {
		finish(false)
		return
	}
	c := ui.Current()
	theme := *c.Theme()
	theme.TooltipWarm = -1
	pal := glassMenuColors(&theme, p.editor.page)
	state := p.state
	var recent []string
	if read := p.editor.mount.options.RecentEmoji; read != nil {
		recent = read()
	}
	ui.DynamicOn(c.Size().Get, func(size ui.Size) {
		w := min(float32(360), size.Width-84)
		h := min(float32(390), size.Height-84)
		cols := min(10, max(1, int((w-4)/32)))
		ui.Themed(&theme).Style(s.Background(s.Transparent), s.Width(w), s.Height(h), s.Gap(8)).KeepFocus().Children(func() {
			ui.Row().Style(s.Height(48), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Box().Style(s.Width(48), s.Height(48), s.Radius(10), s.Background(pal.text.Alpha(.06)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.DynamicOn(state.glyph.Get, func(g string) {
						if g == "" {
							ui.Icon(iconSmile).Style(s.FontSize(26), s.TextColor(pal.muted))
							return
						}
						ui.Text(g).Style(s.FontSize(32), s.NoWrap(true), s.Translate(0, -2))
					})
				})
				ui.Text(i18n.T("页面图标")).Style(s.Grow(1), s.FontSize(15), s.FontWeight(600), s.TextColor(pal.text))
				if p.doc.Icon != "" {
					ui.ButtonBase().Label(i18n.T("移除图标")).KeepFocus().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(5), s.Padding(6), s.Radius(8), s.Hover(s.Background(pal.highlight)), s.Cursor(s.CursorPointer)).OnClick(func() { state.glyph.Set(""); finish(true) }).Children(func() {
						ui.Icon(iconTrash).Style(s.FontSize(14), s.TextColor(pal.muted))
						ui.Text(i18n.T("移除图标")).Style(s.FontSize(13), s.TextColor(pal.muted))
					})
				}
			})
			state.view(pal, recent, cols, func(g string) { state.glyph.Set(g); state.selected.Set(-1) }, finish)
		})
	})
}
