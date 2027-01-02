package uimenu

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// editMenu attaches the platform's editing commands to the field. The menu
// takes keyboard focus while open and returns it to the field when dismissed.
func editMenu(el ui.Element, opening func()) {
	el.OnMenuPress(func(ui.Point) {
		if !el.Focused() {
			el.Focus(ui.FocusOptions{PreventScroll: true})
		}
	})
	el.PopoverMenu(func(m *ui.Menu) {
		if opening != nil {
			opening()
		}
		DismissNativeIME()
		m.Style(Panel(), s.Width(204))
		m.EditItems()
	})
}

func TextInput(value *string) *ui.TextInputElement {
	draft := ui.NewSignal(*value)
	return BoundTextInput(draft).OnChange(func() { *value = draft.Peek() })
}

func BoundTextInput(draft *ui.Signal[string]) *ui.TextInputElement {
	return BoundTextInputWithMenu(draft, nil)
}

// BoundTextInputWithMenu attaches the standard editing menu to a text input
// and runs onMenuOpen whenever that menu opens.
func BoundTextInputWithMenu(draft *ui.Signal[string], onMenuOpen func()) *ui.TextInputElement {
	in := ui.TextInput(draft)
	editMenu(in.Element, onMenuOpen)
	return in
}

func TextArea(value *string) *ui.TextAreaElement {
	draft := ui.NewSignal(*value)
	return BoundTextArea(draft).OnChange(func() { *value = draft.Peek() })
}

func BoundTextArea(draft *ui.Signal[string]) *ui.TextAreaElement {
	in := ui.TextArea(draft)
	editMenu(in.Element, nil)
	return in
}

// InlineInput finishes an edit exactly once. Tab traverses editable cells
// when the caller provides a step callback, otherwise it follows normal focus.
func InlineInput(value *string, commit, cancel func(), step func(int)) *ui.TextInputElement {
	return inlineInput(value, commit, commit, cancel, step)
}

// CellInput finishes an inline table-cell edit exactly once while distinguishing
// an explicit Enter submit from an external focus blur so callers can return
// keyboard focus to the grid on Enter/Esc without stealing focus on outside click.
func CellInput(value *string, submit, blur, cancel func(), step func(int)) *ui.TextInputElement {
	return inlineInput(value, submit, blur, cancel, step)
}

// RenameInput allows submitting a name to open it while a blur only saves it.
func RenameInput(value *string, submit, blur, cancel func()) *ui.TextInputElement {
	return inlineInput(value, submit, blur, cancel, nil)
}

// inlineEdit is an inline edit that is not finished.
type inlineEdit struct {
	leave func()
	value *string
	draft *ui.Signal[string]
	in    *ui.TextInputElement
}

// editing has the inline edit of each window that has the keyboard, or had it
// last.
var editing = map[*ui.Context]*inlineEdit{}

// FinishEdit finishes the inline edit in the window of c as a press outside its
// field does. A field that goes away together with its page, as a shortcut
// opens another one, does not hear that it lost the focus.
func FinishEdit(c *ui.Context) {
	if edit := editing[c]; edit != nil {
		edit.leave()
	}
}

func inlineInput(value *string, submit, blur, cancel func(), step func(int)) *ui.TextInputElement {
	draft := ui.NewSignal(*value)
	in := ui.TextInput(draft).OnChange(func() { *value = draft.Peek() })
	c, edit := ui.Current(), &inlineEdit{value: value, draft: draft, in: in}
	// A view made anew in other colors goes on with the edit where the caret is.
	if was := editing[c]; was != nil && was.value == value && was.draft.Peek() == *value && ui.Untrack(was.in.Focused) {
		in.SetTextSelection(was.in.TextSelection())
	}
	over := func() {
		if editing[c] == edit {
			delete(editing, c)
		}
	}
	ui.OnCleanup(over)
	menuFocus, finished := false, false
	editMenu(in.Element, func() { menuFocus = true })
	finish := func(action func()) {
		if !finished {
			finished = true
			over()
			action()
		}
	}
	edit.leave = func() { finish(blur) }
	in.OnFocus(func(focused bool) {
		if focused {
			menuFocus = false
			if !finished {
				editing[c] = edit
			}
		} else if !menuFocus {
			finish(blur)
		}
	})
	in.OnSubmit(func() {
		if strings.TrimSpace(*value) == "" && step == nil {
			submit()
			return
		}
		finish(submit)
	})
	in.OnTextKey(func(k ui.TextKey) bool {
		switch {
		case k.Key == ui.KeyEscape && k.Mods == 0:
			finish(cancel)
		case k.Key == ui.KeyTab && step != nil && k.Mods&^ui.Shift == 0:
			direction := 1
			if k.Mods == ui.Shift {
				direction = -1
			}
			finish(func() { submit(); step(direction) })
		default:
			return false
		}
		return true
	})
	return in
}

// EditingTextArea keeps an inline edit alive while the field's Edit menu has
// the keyboard. Clicking another control commits the draft.
func EditingTextArea(value *ui.Signal[string], finish func()) *ui.TextAreaElement {
	field := ui.TextArea(value)
	menuFocus := false
	editMenu(field.Element, func() { menuFocus = true })
	field.OnFocus(func(focused bool) {
		if focused {
			menuFocus = false
		} else if !menuFocus {
			finish()
		}
	})
	return field
}
