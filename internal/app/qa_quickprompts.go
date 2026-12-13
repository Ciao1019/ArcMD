package app

import (
	"strings"
	"unicode/utf8"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/egoist/mygo/ui"
)

type qaQuickAction struct {
	kind, label, menuLabel string
	icon                   *ui.SVG
	selection, document    string
}

var qaSelectionQuickActions = []qaQuickAction{
	{"polish", "润色", "润色选区", iconSparkles,
		"请润色当前选中的内容，优化表达与流畅度，保持原意不变，并直接修改文档中对应段落。",
		"请润色当前文档的内容，优化表达与流畅度，保持原意不变。"},
	{"rewrite", "改写", "改写表达", iconPencil,
		"请改写当前选中的内容，使其更清晰简洁、结构更有条理，并直接修改文档中对应段落。",
		"请改写当前文档的内容，使其更清晰简洁、结构更有条理。"},
	{"translate", "翻译", "翻译选区", iconArrowLeftRight,
		"请将当前选中的内容翻译为英文（若原文为英文则翻译为中文），保留原有格式与专业术语。",
		"请将当前文档的内容翻译为英文（若原文为英文则翻译为中文），保留原有格式与专业术语。"},
	{"summarize", "总结", "总结选区", iconAlignJustify,
		"请总结当前选中的内容，提炼核心要点与关键结论。",
		"请总结当前文档的核心内容、关键结论与待办事项。"},
}

func qaBuiltinQuickPrompt(id string) (qaQuickAction, bool) {
	for _, action := range qaSelectionQuickActions {
		if action.kind == id {
			return action, true
		}
	}
	return qaQuickAction{}, false
}

func qaQuickPromptLabel(item prefs.QuickPrompt) string {
	if name := strings.TrimSpace(item.Name); name != "" {
		return name
	}
	if b, ok := qaBuiltinQuickPrompt(item.ID); ok {
		return i18n.T(b.label)
	}
	return item.ID
}

func qaQuickPromptMenuLabel(item prefs.QuickPrompt) string {
	if name := strings.TrimSpace(item.Name); name != "" {
		return name
	}
	if b, ok := qaBuiltinQuickPrompt(item.ID); ok {
		return i18n.T(b.menuLabel)
	}
	return item.ID
}

func qaQuickPromptIcon(id string) *ui.SVG {
	if b, ok := qaBuiltinQuickPrompt(id); ok {
		return b.icon
	}
	return iconSparkles
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	if maxRunes == 1 {
		return "…"
	}
	return capRunes(s, maxRunes-1) + "…"
}

func (a *App) qaQuickPromptOverride(kind string) string {
	item, ok := a.prefs.AI.FindQuickPrompt(kind)
	if !ok {
		return ""
	}
	return strings.TrimSpace(item.Prompt)
}

func (a *App) qaQuickPrompt(kind string, selected bool) string {
	if override := a.qaQuickPromptOverride(kind); override != "" {
		target := i18n.T("当前文档")
		if selected {
			target = i18n.T("当前选中的内容")
		}
		// Substitute only the localized target description. Selected text is
		// supplied separately by the existing assistant context and its limits.
		if strings.Contains(override, "{{target}}") {
			return strings.ReplaceAll(override, "{{target}}", target)
		}
		if selected {
			return override + "\n\n" + i18n.T("请对当前选中的内容执行上述操作。")
		}
		return override + "\n\n" + i18n.T("请对当前文档执行上述操作。")
	}
	if action, ok := qaBuiltinQuickPrompt(kind); ok {
		if selected {
			return i18n.T(action.selection)
		}
		return i18n.T(action.document)
	}
	return ""
}

func (a *App) qaQuickPromptsSignature() string {
	items := a.prefs.AI.EffectiveQuickPrompts()
	var b strings.Builder
	for _, item := range items {
		b.WriteString(item.ID)
		b.WriteByte('\x1f')
		b.WriteString(qaQuickPromptLabel(item))
		b.WriteByte('\x1e')
	}
	return b.String()
}

func (a *App) qaEditorShortcuts() []editor.AssistantShortcut {
	items := a.prefs.AI.EffectiveQuickPrompts()
	out := make([]editor.AssistantShortcut, 0, len(items))
	for _, item := range items {
		out = append(out, editor.AssistantShortcut{ID: item.ID, Label: qaQuickPromptMenuLabel(item)})
	}
	return out
}
