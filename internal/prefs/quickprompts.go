package prefs

import (
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	CustomQuickPromptPrefix = "custom-"
	MaxQuickPrompts         = 20
	MaxQuickPromptName      = 48
	MaxQuickPromptText      = 8000
)

var defaultQuickPromptIDs = []string{"polish", "rewrite", "translate", "summarize"}

// QuickPrompt is an assistant quick-action shortcut. ID is stable across
// editing and renaming. For built-in IDs, an empty Name or Prompt inherits the
// app's localized default.
type QuickPrompt struct {
	ID     string `json:"id"`
	Name   string `json:"name,omitempty"`
	Prompt string `json:"prompt,omitempty"`
}

// DefaultQuickPrompts returns the default ordered list of built-in shortcuts.
func DefaultQuickPrompts() []QuickPrompt {
	out := make([]QuickPrompt, len(defaultQuickPromptIDs))
	for i, id := range defaultQuickPromptIDs {
		out[i] = QuickPrompt{ID: id}
	}
	return out
}

func IsBuiltinQuickPrompt(id string) bool {
	return slices.Contains(defaultQuickPromptIDs, id)
}

func ValidQuickPromptName(name string) bool {
	name = strings.TrimSpace(name)
	return name != "" && !strings.ContainsAny(name, "\r\n\t") && utf8.RuneCountInString(name) <= MaxQuickPromptName
}

func ValidQuickPromptText(prompt string) bool {
	prompt = strings.TrimSpace(prompt)
	return prompt != "" && utf8.RuneCountInString(prompt) <= MaxQuickPromptText
}

func validCustomQuickPromptID(id string) bool {
	suffix, ok := strings.CutPrefix(id, CustomQuickPromptPrefix)
	if !ok || len(suffix) == 0 || len(suffix) > 64 {
		return false
	}
	for _, r := range suffix {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

func isDefaultQuickPrompts(items []QuickPrompt) bool {
	if len(items) != len(defaultQuickPromptIDs) {
		return false
	}
	for i, id := range defaultQuickPromptIDs {
		if items[i].ID != id || items[i].Name != "" || items[i].Prompt != "" {
			return false
		}
	}
	return true
}

// EffectiveQuickPrompts returns the active ordered quick-prompt list.
func (a *AI) EffectiveQuickPrompts() []QuickPrompt {
	if a == nil || a.QuickPrompts == nil {
		return DefaultQuickPrompts()
	}
	return slices.Clone(*a.QuickPrompts)
}

// HasCustomQuickPrompts reports whether the quick-prompt list differs from the
// default built-in list.
func (a *AI) HasCustomQuickPrompts() bool {
	if a == nil || a.QuickPrompts == nil {
		return false
	}
	return !isDefaultQuickPrompts(*a.QuickPrompts)
}

// FindQuickPrompt looks up a shortcut by ID in the active list.
func (a *AI) FindQuickPrompt(id string) (QuickPrompt, bool) {
	for _, item := range a.EffectiveQuickPrompts() {
		if item.ID == id {
			return item, true
		}
	}
	return QuickPrompt{}, false
}

// SetQuickPrompts replaces the stored shortcut list and normalizes it.
func (a *AI) SetQuickPrompts(items []QuickPrompt) {
	if a == nil {
		return
	}
	cp := make([]QuickPrompt, len(items))
	copy(cp, items)
	a.QuickPrompts = &cp
	a.normalizeQuickPrompts()
}

// MoveQuickPrompt moves the shortcut with ID to target index to (clamped to
// [0, len-1]) and reports whether the order changed.
func (a *AI) MoveQuickPrompt(id string, to int) bool {
	if a == nil {
		return false
	}
	list := a.EffectiveQuickPrompts()
	from := slices.IndexFunc(list, func(item QuickPrompt) bool { return item.ID == id })
	if from < 0 || len(list) < 2 {
		return false
	}
	to = min(max(to, 0), len(list)-1)
	if from == to {
		return false
	}
	item := list[from]
	list = slices.Delete(list, from, from+1)
	list = slices.Insert(list, to, item)
	a.SetQuickPrompts(list)
	return true
}

// ResetQuickPrompts restores the default built-in shortcuts.
func (a *AI) ResetQuickPrompts() {
	if a == nil {
		return
	}
	a.QuickPrompts = nil
}

func (a *AI) normalizeQuickPrompts() {
	if a.QuickPrompts == nil {
		return
	}
	src := *a.QuickPrompts
	seen := make(map[string]bool, min(len(src), MaxQuickPrompts))
	valid := make([]QuickPrompt, 0, min(len(src), MaxQuickPrompts))
	for _, item := range src {
		if seen[item.ID] {
			continue
		}
		item.Name = strings.TrimSpace(item.Name)
		item.Prompt = strings.TrimSpace(item.Prompt)
		switch {
		case IsBuiltinQuickPrompt(item.ID):
			if item.Name != "" && !ValidQuickPromptName(item.Name) {
				item.Name = ""
			}
			if item.Prompt != "" && !ValidQuickPromptText(item.Prompt) {
				item.Prompt = ""
			}
		case validCustomQuickPromptID(item.ID):
			if !ValidQuickPromptName(item.Name) || !ValidQuickPromptText(item.Prompt) {
				continue
			}
		default:
			continue
		}
		valid = append(valid, item)
		seen[item.ID] = true
		if len(valid) == MaxQuickPrompts {
			break
		}
	}
	if isDefaultQuickPrompts(valid) {
		a.QuickPrompts = nil
		return
	}
	a.QuickPrompts = &valid
}
