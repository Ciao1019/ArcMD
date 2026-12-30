package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCodeBlockShortcutRebinds(t *testing.T) {
	a, tt := newTestApp(t)
	writePage(t, a, "Code.md", "first\n\nsecond\n")
	a.open("Code.md")
	settle(tt)
	press := func(mods ui.Modifiers, key ui.Key) string {
		t.Helper()
		focusDocument(a, tt)
		first := a.doc.ed.Doc.Leaves()[0]
		a.doc.ed.SetSelection(first.Start, first.End)
		tt.Frame()
		tt.Key(mods, key)
		tt.Frame()
		kind := a.doc.ed.Doc.Blocks[0].Kind
		a.doc.ed.Undo()
		return kind
	}

	standard := combo(ui.Cmd|ui.Shift, ui.KeyK)
	if kind := press(standard.Mods, standard.Key); kind != "code" {
		t.Fatalf("%s made %q, want a code block", standard.Label(), kind)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
	tt.Type("插入代码块")
	settle(tt)
	if !tt.HasExactText(standard.Label()) {
		t.Fatalf("the command bar does not show %s: %q", standard.Label(), tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if got, want := a.toolbarItemTooltip(toolbarItemByID["code-block"]), "插入代码块 ("+standard.Label()+")"; got != want {
		t.Fatalf("toolbar tooltip %q, want %q", got, want)
	}

	// Typora's key on macOS can be recorded over the key of comments.
	custom := combo(ui.Cmd|ui.Alt, ui.KeyC)
	a.openSettings(tabShortcuts)
	scrollSettingsTo(t, tt, "更改快捷键：代码块")
	if err := tt.Click("更改快捷键：代码块"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(custom.Mods, custom.Key)
	tt.Frame()
	reloaded, err := a.prefStore.Load()
	if err != nil || a.keyLabel("code-block") != custom.Label() || reloaded.Keys["code-block"] != "Cmd+Alt+C" {
		t.Fatalf("recorded %q, saved %q, err %v", a.keyLabel("code-block"), reloaded.Keys["code-block"], err)
	}
	a.settingsOpen = false
	settle(tt)
	if old, now := press(standard.Mods, standard.Key), press(custom.Mods, custom.Key); old != "paragraph" || now != "code" {
		t.Fatalf("the old key made %q and the new key %q", old, now)
	}
}

// A key given to another command before code blocks had one stays with it.
func TestCodeBlockShortcutKeepsExistingBinding(t *testing.T) {
	a, tt := newTestApp(t)
	a.prefs.Keys = map[string]string{"bold": "Cmd+Shift+K"}
	a.bindingsChanged()
	a.savePrefs()
	caretAtEnd(a, tt)
	tt.Type("x")
	ed := a.doc.ed
	ed.SetSelection(ed.Len()-1, ed.Len())
	tt.Frame()
	blocks := len(ed.Doc.Blocks)
	tt.Key(ui.Cmd|ui.Shift, ui.KeyK)
	tt.Frame()
	if !ed.CurrentStyle().Bold || len(ed.Doc.Blocks) != blocks || a.keyLabel("code-block") != "" {
		t.Fatalf("bold %v, code block key %q", ed.CurrentStyle().Bold, a.keyLabel("code-block"))
	}
	a.resetKeys("bold")
	if a.keyLabel("code-block") == "" {
		t.Fatal("the freed key did not return to code blocks")
	}
}
