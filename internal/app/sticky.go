package app

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Ciao1019/ArcMD/internal/fsutil"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The sticky note is a small floating panel, in the manner of Spotlight and
// Raycast: the shortcut shows it over every app without taking the active
// app away, Escape appends what was typed to 速记.md, and the panel is closed
// rather than hidden, so it never counts as a window that keeps the app
// running after its last document window closed (App.lastWindowClosed counts
// every live window, hidden ones included).
const (
	stickyShortcut = "Cmd+Shift+C"
	// stickyShortcutAlt is what the panel falls back to when the desktop or
	// another app already owns the shortcut above.
	stickyShortcutAlt = "Ctrl+Shift+K"
	stickyFileName    = "速记.md"
	stickyWidth       = 460
	stickyHeight      = 340
	// stickyEcho is how long the panel shows what became of the note before it
	// goes away. Long enough to read a line, short enough that Escape still
	// feels like getting back to the app behind it.
	stickyEcho = 160 * time.Millisecond
	// stickyRecentMax is how many earlier notes the "最近" layer lists, and
	// stickyTailBytes how much of the file's end it reads to find them.
	stickyRecentMax = 3
	stickyTailBytes = 8 << 10
)

// stickyPhase is what the panel shows: the text being written, or how the
// last save went.
type stickyPhase int

const (
	stickyWriting stickyPhase = iota
	stickySaved
	stickyFailed
)

// stickyNote is one dated section of the note's file, as the "最近" layer
// lists it.
type stickyNote struct {
	when string
	text string
}

// stickyState is the note's panel and what it holds between shows.
type stickyState struct {
	panel      *mygo.Window
	draft      string // kept here so a reopened panel shows what was left
	message    string // what the last save said, while it is on screen
	recent     []stickyNote
	phase      *ui.Signal[stickyPhase]
	recentOpen *ui.Signal[bool]
	ctx        *ui.Context
	registered string
	open       bool
	closing    bool
	keptDraft  bool // the draft is here because the panel was dismissed, not saved
}

// startStickyShortcut registers the global shortcut that shows the panel, and
// takes it back when the app quits.
func (a *App) startStickyShortcut() {
	if a.sticky.registered != "" {
		return
	}
	shortcut := stickyShortcut
	if err := mygo.GlobalShortcut.Register(shortcut, a.toggleSticky); err != nil {
		alt := stickyShortcutAlt
		if err := mygo.GlobalShortcut.Register(alt, a.toggleSticky); err != nil {
			a.notify("速记快捷键 %s 注册失败，可能被其他应用占用。", stickyKeys(stickyShortcut))
			return
		}
		shortcut = alt
		a.notify("%s 已被占用，速记改用 %s。", stickyKeys(stickyShortcut), stickyKeys(alt))
	}
	a.sticky.registered = shortcut
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		if a.sticky.registered != "" {
			mygo.GlobalShortcut.Unregister(a.sticky.registered)
			a.sticky.registered = ""
		}
	})
}

// toggleSticky shows the panel, or saves and puts it away.
func (a *App) toggleSticky() {
	if a.sticky.open {
		a.stickySave()
		return
	}
	a.showSticky()
}

// showSticky opens the panel on the display holding the pointer, a third of
// the way down, and gives its text the keyboard.
func (a *App) showSticky() {
	if a.sticky.open || a.quitting {
		return
	}
	if a.sticky.panel == nil {
		a.newStickyPanel()
	}
	if a.sticky.panel == nil {
		return
	}
	d := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	w, h := a.sticky.panel.Size()
	a.sticky.panel.SetPosition(d.WorkArea.X+(d.WorkArea.Width-w)/2, d.WorkArea.Y+(d.WorkArea.Height-h)/3)
	a.sticky.open = true
	a.sticky.closing = false
	a.sticky.message = ""
	a.sticky.recent = readStickyRecent(a.stickyPath(), stickyRecentMax)
	if a.sticky.phase != nil {
		a.sticky.phase.Set(stickyWriting)
	}
	if a.sticky.recentOpen != nil {
		a.sticky.recentOpen.Set(false)
	}
	a.sticky.panel.Show()
}

// stickySave writes the draft to the note's file and puts the panel away,
// showing what happened first. A failed write keeps the panel open with the
// text still in it: losing what someone typed is worse than a panel that
// stays a moment longer.
func (a *App) stickySave() {
	if a.sticky.closing {
		return
	}
	text := strings.TrimRight(a.sticky.draft, "\r\n")
	if strings.TrimSpace(text) == "" {
		a.stickyClose()
		return
	}
	path := a.stickyPath()
	if path == "" {
		a.stickyFail(i18n.T("没有可写入的位置，内容仍在面板里"))
		return
	}
	if err := appendStickyEntry(path, text); err != nil {
		a.stickyFail(fmt.Sprintf(i18n.T("写入失败：%v"), err))
		return
	}
	a.sticky.draft = ""
	a.sticky.keptDraft = false
	a.sticky.message = fmt.Sprintf(i18n.T("已存入 %s"), a.stickyTargetLabel())
	a.sticky.recent = readStickyRecent(path, stickyRecentMax)
	if a.sticky.phase != nil {
		a.sticky.phase.Set(stickySaved)
	}
	if !a.quitting {
		a.refreshTree()
		a.refreshSearch()
		if a.stickyInSpace() {
			a.syncStickyDocument(path)
		}
	}
	// Let the result line be read, then go: Escape should still feel like
	// getting back to the app behind the note.
	a.sticky.closing = true
	if a.sticky.ctx != nil {
		a.sticky.ctx.After(stickyEcho, a.stickyClose)
		return
	}
	a.stickyClose()
}

// stickyDismiss puts the panel away without writing: losing focus is not a
// commit. What was typed stays here, so the next show brings it back.
func (a *App) stickyDismiss() {
	if !a.sticky.open || a.sticky.closing {
		return
	}
	if strings.TrimSpace(a.sticky.draft) != "" {
		a.sticky.keptDraft = true
	}
	a.stickyClose()
}

// stickyFail keeps the panel open and says what went wrong.
func (a *App) stickyFail(message string) {
	a.sticky.message = message
	a.sticky.keptDraft = false
	if a.sticky.phase != nil {
		a.sticky.phase.Set(stickyFailed)
	}
}

// stickyOnQuit writes what is still in the panel before the app goes away.
// Quitting is not losing focus: the text someone left there is theirs to keep.
func (a *App) stickyOnQuit() {
	if a.sticky.panel == nil || a.sticky.closing {
		return
	}
	text := strings.TrimRight(a.sticky.draft, "\r\n")
	if strings.TrimSpace(text) == "" {
		return
	}
	if path := a.stickyPath(); path != "" {
		appendStickyEntry(path, text)
	}
}

// stickyClose closes the panel so no window outlives the note.
func (a *App) stickyClose() {
	win := a.sticky.panel
	a.sticky.panel = nil
	a.sticky.open = false
	a.sticky.closing = false
	a.sticky.ctx = nil
	a.sticky.phase = nil
	a.sticky.recentOpen = nil
	if win != nil {
		win.Close()
	}
}

// newStickyPanel creates the floating panel: no frame, round corners, over
// every app on any Space, and never in the taskbar or the app switcher.
func (a *App) newStickyPanel() {
	a.sticky.phase = ui.NewSignal(stickyWriting)
	a.sticky.recentOpen = ui.NewSignal(false)
	win := newAppWindow(mygo.WindowOptions{
		Title:           i18n.T("速记"),
		Panel:           true,
		Hidden:          true,
		Frameless:       true,
		CornerRadius:    16,
		Width:           stickyWidth,
		Height:          stickyHeight,
		DisableResize:   true,
		DisableMinimize: true,
		DisableMaximize: true,
		SkipTaskbar:     true,
		BackgroundColor: "light-dark(#ffffff,#1e1e20)",
	}, a.stickyView)
	// A window with a material leaves its own background transparent, which
	// on this panel means showing the document behind it. The note is its
	// own paper, so drop the material.
	win.SetVibrancy(mygo.VibrancyNone)
	win.OnBlur(a.stickyDismiss)
	a.sticky.panel = win
}

// stickyView draws the note: where it goes, the text, and what Escape does.
func (a *App) stickyView() {
	c := ui.Current()
	t := c.Theme()
	// A tester renders this view without the panel, so the signals it reads
	// may not be there yet.
	if a.sticky.phase == nil {
		a.sticky.phase = ui.NewSignal(stickyWriting)
	}
	if a.sticky.recentOpen == nil {
		a.sticky.recentOpen = ui.NewSignal(false)
	}
	a.sticky.ctx = c
	// The root fills the window: its background is the note's paper, and the
	// corners are cut so the frame's rounding shows.
	c.Root().Style(s.Background(t.Background), s.Radius(16), s.Overflow(s.Clip))
	a.stickyBindKeys()

	draft := ui.NewSignal(a.sticky.draft)
	// The paper is its own layer, and it is the surface colour rather than
	// the theme's Background: Background means "let the window show through",
	// and a panel's window leaves that transparent, so the note would be a
	// hole onto the document behind it.
	ui.Box().Style(
		s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
		s.Background(t.Surface), s.Radius(16),
	)
	// The binding line is the column's left border: a strip of the space's
	// colour down the edge, the way a notepad has one, that needs no extra
	// element to fill the height.
	ui.Column().Style(
		s.Width(stickyWidth), s.Height(stickyHeight),
		s.Padding(16, 20), s.Gap(10),
		s.BorderWidth(0, 0, 0, 2), s.BorderColor(t.Accent),
	).Children(func() {
		a.stickyHead(t)
		ui.Show(func() bool { return a.sticky.phase.Get() == stickyWriting }, func() {
			ui.TextArea(draft).
				Placeholder(i18n.T("记点什么…")).
				OnChange(func() { a.sticky.draft = draft.Peek() }).
				Style(s.Grow(1), s.FontSize(15), s.BorderWidth(0), s.Background(t.Surface)).
				Label(i18n.T("速记内容")).
				FocusRing(false).
				AutoFocus()
		})
		ui.Show(func() bool { return a.sticky.phase.Get() != stickyWriting }, func() {
			ui.Text(func() string {
				if a.sticky.phase.Get() == stickySaved {
					return "✓ " + a.sticky.message
				}
				return a.sticky.message
			}).Style(s.Grow(1), s.FontSize(14), s.TextColor(t.Text))
		})
		a.stickyFoot(t)
	})
	if len(a.sticky.recent) > 0 {
		a.stickyRecentLayer(t)
	}
}

// stickyHead is the one line above the text: the space it lands in and the
// shortcut that opened it.
func (a *App) stickyHead(t *ui.Theme) {
	ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(t.Accent))
		ui.Text(a.stickyTargetLabel()).Style(s.FontSize(11.5), s.TextColor(t.TextMuted), s.NoWrap(true))
		ui.Spacer().Style(s.Grow(1))
		ui.Text(a.stickyKeyLabel()).Style(s.FontSize(11), s.TextColor(t.TextMuted), s.NoWrap(true))
	})
}

// stickyFoot is the line under the text: what Escape does, or what happened.
func (a *App) stickyFoot(t *ui.Theme) {
	ui.Text(func() string {
		// The result is the middle of the panel while it shows; repeating it
		// here would say the same thing twice.
		if a.sticky.phase.Get() != stickyWriting {
			return ""
		}
		if a.showingRecent() {
			return i18n.T("再次按 Alt+↑ 收起")
		}
		if a.sticky.keptDraft {
			return i18n.T("草稿未存入，下次呼出带回来")
		}
		return i18n.T("Esc 收起即存入 · ⌘↩ 存入 · Alt+↑ 最近")
	}).Style(s.FontSize(11), s.TextColor(t.TextMuted), s.NoWrap(true))
}

// stickyRecentLayer lists the last few notes over the bottom of the panel,
// rather than squeezing the text: the note is for writing first.
func (a *App) stickyRecentLayer(t *ui.Theme) {
	ui.Show(func() bool { return a.sticky.recentOpen.Get() }, func() {
		ui.Column().Style(
			s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0),
			s.Background(t.Surface), s.BorderWidth(1), s.BorderColor(t.Border),
			s.Padding(12, 20), s.Gap(6), s.ZIndex(2),
		).Children(func() {
			ui.Text(i18n.T("最近")).Style(s.FontSize(11), s.TextColor(t.TextMuted), s.FontWeight(600))
			for _, note := range a.sticky.recent {
				ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Text(note.when).Style(s.FontSize(11), s.TextColor(t.TextMuted), s.NoWrap(true))
					ui.Text(note.text).Style(s.FontSize(12.5), s.TextColor(t.Text), s.NoWrap(true))
				})
			}
		})
	})
}

// stickyBindKeys wires the keys the panel answers to.
func (a *App) stickyBindKeys() {
	ui.Shortcut(0, ui.KeyEscape, func() { a.stickySave() })
	ui.Shortcut(ui.Cmd, ui.KeyW, func() { a.stickySave() })
	ui.Shortcut(ui.Cmd, ui.KeyEnter, func() { a.stickySave() })
	ui.Shortcut(ui.Cmd|ui.Alt, ui.KeyUp, func() {
		if a.sticky.recentOpen == nil || len(a.sticky.recent) == 0 {
			return
		}
		a.sticky.recentOpen.Set(!a.sticky.recentOpen.Peek())
	})
}

// showingRecent reports whether the "最近" layer is open.
func (a *App) showingRecent() bool {
	return a.sticky.recentOpen != nil && a.sticky.recentOpen.Peek()
}

// stickyKeyLabel spells the shortcut as the platform does.
func (a *App) stickyKeyLabel() string {
	if a.sticky.registered == "" {
		return ""
	}
	return stickyKeys(a.sticky.registered)
}

// stickyKeys spells a shortcut the way the platform writes it.
func stickyKeys(shortcut string) string {
	return strings.NewReplacer(
		"CmdOrCtrl+", "⌘", "Cmd+", "⌘", "Ctrl+", "⌃", "Alt+", "⌥", "Shift+", "⇧",
	).Replace(shortcut)
}

// stickyPath returns the file the note appends to: 速记.md at the root of the
// active space, or one in the config folder when the space is external or
// there is none.
func (a *App) stickyPath() string {
	path, _ := a.stickyTargetPath()
	return path
}

// stickyTargetPath returns the file and whether it is inside the space.
func (a *App) stickyTargetPath() (string, bool) {
	if sp := a.state.ActiveSpace(); sp != nil && !sp.IsExternal() && sp.Root != "" {
		return filepath.Join(sp.Root, stickyFileName), true
	}
	if a.cfg.ConfigDir != "" {
		return filepath.Join(a.cfg.ConfigDir, stickyFileName), false
	}
	return "", false
}

// stickyInSpace reports whether the note lands inside the active space.
func (a *App) stickyInSpace() bool {
	_, inSpace := a.stickyTargetPath()
	return inSpace
}

// stickyTargetLabel names the note the way people say it: the space it lands
// in and the file, never a long absolute path the row would cut off.
func (a *App) stickyTargetLabel() string {
	if sp := a.state.ActiveSpace(); sp != nil && !sp.IsExternal() && sp.Root != "" {
		return sp.Name + " / " + stickyFileName
	}
	return stickyFileName
}

// syncStickyDocument tells an open copy of 速记.md that the file changed, so
// it reloads instead of overwriting the note with what it last read.
func (a *App) syncStickyDocument(path string) {
	rel := stickyFileName
	for _, d := range a.residentDocuments() {
		if d == nil || d.space == nil || d.rel != rel {
			continue
		}
		if filepath.Join(d.space.Root, filepath.FromSlash(rel)) != path {
			continue
		}
		a.withDocument(d, a.checkDisk)
	}
}

// appendStickyEntry adds a dated section to the note's file, creating it with
// a title when it does not exist yet.
func appendStickyEntry(path, text string) error {
	var b []byte
	old, err := os.ReadFile(path)
	switch {
	case err == nil:
		b = old
	case errors.Is(err, os.ErrNotExist):
		b = []byte("# 速记\n")
	default:
		return err
	}
	b = bytes.TrimRight(b, "\r\n")
	if len(b) > 0 {
		b = append(b, '\n', '\n')
	}
	stamp := time.Now().Format("2006-01-02 15:04")
	b = append(b, []byte("## "+stamp+"\n\n")...)
	b = append(b, []byte(text)...)
	b = append(b, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(path, b, 0o644)
}

// readStickyRecent returns the last max sections of the note's file, reading
// only its end so a long file costs nothing.
func readStickyRecent(path string, max int) []stickyNote {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.Size() == 0 {
		return nil
	}
	start := int64(0)
	if size := info.Size(); size > stickyTailBytes {
		start = size - stickyTailBytes
	}
	buf := make([]byte, info.Size()-start)
	if _, err := file.ReadAt(buf, start); err != nil {
		return nil
	}
	return parseStickyRecent(string(buf), max)
}

// parseStickyRecent turns the tail of the note's file into the sections it
// holds, newest last. A tail may start mid-section, which is why the first
// piece is skipped.
func parseStickyRecent(body string, max int) []stickyNote {
	blocks := strings.Split(body, "\n## ")
	notes := make([]stickyNote, 0, len(blocks))
	for i, block := range blocks {
		if i == 0 {
			continue // the file title, or the middle of a section the tail cut
		}
		lines := strings.Split(block, "\n")
		if len(lines) == 0 {
			continue
		}
		when := strings.TrimSpace(lines[0])
		text := ""
		for _, line := range lines[1:] {
			if trimmed := strings.TrimSpace(line); trimmed != "" {
				text = trimmed
				break
			}
		}
		if when == "" || text == "" {
			continue
		}
		notes = append(notes, stickyNote{when: when, text: text})
	}
	if len(notes) > max {
		notes = notes[len(notes)-max:]
	}
	return notes
}
