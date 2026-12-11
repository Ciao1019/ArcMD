package app

import (
	"crypto/rand"
	"slices"
	"strings"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) settingsQuickPrompts(pal settingsLook) {
	settingsSection(pal, i18n.T("快捷提示词"), i18n.T("用于助手的选区按钮和编辑器右键「交给助手」。保存后生效，文档写入仍遵循原有权限。"))
	const create = "new"
	ai := &a.prefs.AI
	initial := ""
	if list := ai.EffectiveQuickPrompts(); len(list) > 0 {
		initial = list[0].ID
	}
	selected := ui.NewSignal(initial)
	resetGen := ui.NewSignal(0)
	previous := initial
	drafts := make(map[string]*prefs.QuickPrompt)

	resolveSelected := func(id string) string {
		if id == create {
			return create
		}
		if _, ok := ai.FindQuickPrompt(id); ok {
			return id
		}
		if list := ai.EffectiveQuickPrompts(); len(list) > 0 {
			return list[0].ID
		}
		return ""
	}
	restoreDefaults := func() {
		for _, d := range drafts {
			d.Name = ""
			d.Prompt = ""
		}
		clear(drafts)
		ai.ResetQuickPrompts()
		selected.Set(qaSelectionQuickActions[0].kind)
		resetGen.Set(resetGen.Peek() + 1)
		a.savePrefs()
	}

	ui.Column().Key("quick-prompts").Style(style.Padding(14, 0), style.Gap(12)).Children(func() {
		type toolbarState struct {
			id        string
			label     string
			tooltip   string
			count     int
			hasCustom bool
			sig       string
		}
		ui.DynamicOn(func() toolbarState {
			a.watchModel()
			id := resolveSelected(selected.Get())
			list := ai.EffectiveQuickPrompts()
			st := toolbarState{
				id:        id,
				count:     len(list),
				hasCustom: ai.HasCustomQuickPrompts(),
				sig:       a.qaQuickPromptsSignature(),
			}
			if id == create {
				st.label = i18n.T("切换已有指令")
			} else if item, ok := ai.FindQuickPrompt(id); ok {
				full := qaQuickPromptLabel(item)
				st.label = truncateRunes(full, 16)
				st.tooltip = full
			}
			return st
		}, func(st toolbarState) {
			if st.id == "" {
				return
			}
			ui.Row().Key("quick-prompts-toolbar").Style(style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
				if st.count > 0 {
					picker := a.settingsMenuBtn(pal, "quick-prompt-picker", st.label, func(m *editor.PopupMenu) {
						for _, item := range ai.EffectiveQuickPrompts() {
							itemID := item.ID
							menuChoiceItem(m, qaQuickPromptLabel(item), st.id == itemID).OnClick(func() {
								selected.Set(itemID)
							})
						}
					})
					if st.tooltip != "" && st.tooltip != st.label {
						picker.Tooltip(st.tooltip)
					}
				}
				addDisabled := st.id == create || st.count >= prefs.MaxQuickPrompts
				settingsBtn(pal, "quick-prompt-add", i18n.T("新建快捷指令"), sbtnSecondary, addDisabled).
					Style(style.Height(32)).OnClick(func() {
					previous = resolveSelected(selected.Peek())
					selected.Set(create)
				})
				if st.hasCustom {
					settingsBtn(pal, "quick-prompt-reset-all", i18n.T("恢复默认列表"), sbtnGhost, false).
						Style(style.Height(32)).OnClick(restoreDefaults)
				}
			})
		})

		type formKey struct {
			id  string
			gen int
		}
		ui.DynamicOn(func() formKey {
			a.watchModel()
			return formKey{id: resolveSelected(selected.Get()), gen: resetGen.Get()}
		}, func(fk formKey) {
			id := fk.id
			if id == "" {
				ui.Column().Key("quick-prompts-empty").Style(
					style.Padding(16, 18), style.Gap(10), style.Radius(10),
					style.Background(pal.wellBg), style.BorderWidth(1), style.BorderColor(pal.wellRim),
				).Children(func() {
					ui.Column().Style(style.Gap(3)).Children(func() {
						ui.Text(i18n.T("当前没有快捷提示词")).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(pal.text))
						ui.Text(i18n.T("你可以新建自定义快捷指令，或恢复默认的 4 项内置指令。")).Style(style.FontSize(12), style.LineHeight(1.45), style.TextColor(pal.muted))
					})
					ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(func() {
						settingsBtn(pal, "quick-prompt-add", i18n.T("新建快捷指令"), sbtnPrimary, false).OnClick(func() {
							previous = ""
							selected.Set(create)
						})
						settingsBtn(pal, "quick-prompt-reset-all", i18n.T("恢复默认列表"), sbtnSecondary, false).OnClick(restoreDefaults)
					})
				})
				return
			}

			builtinAction, builtin := qaBuiltinQuickPrompt(id)
			draft := drafts[id]
			if draft == nil {
				draft = &prefs.QuickPrompt{ID: id}
				if item, ok := ai.FindQuickPrompt(id); ok {
					*draft = item
				}
				drafts[id] = draft
			}

			ui.Column().Style(style.Gap(10)).Children(func() {
				ui.Column().Style(style.Gap(5)).Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
						ui.Text(i18n.T("标题")).Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(pal.text))
						if builtin {
							ui.Spacer()
							ui.Text(i18n.T("留空使用默认")).Style(style.FontSize(11.5), style.TextColor(pal.muted))
						}
					})
					namePlaceholder := i18n.T("例如：提炼三条要点")
					if builtin {
						namePlaceholder = i18n.T(builtinAction.label)
					}
					settingsInputStyle(a.textInput(&draft.Name), pal).Placeholder(namePlaceholder).
						Label(i18n.T("快捷指令名称")).Key("quick-prompt-name").Style(style.Width(style.Percent(100)))
				})

				ui.Column().Style(style.Gap(5)).Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
						ui.Text(i18n.T("提示词")).Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(pal.text))
						if builtin {
							ui.Spacer()
							ui.Text(i18n.T("留空使用默认")).Style(style.FontSize(11.5), style.TextColor(pal.muted))
						}
					})
					promptPlaceholder := i18n.T("输入提示词")
					if builtin {
						promptPlaceholder = i18n.T(builtinAction.selection)
					}
					settingsTextAreaStyle(a.textArea(&draft.Prompt).Lines(3, 5), pal).Placeholder(promptPlaceholder).
						Label(i18n.T("快捷指令提示词")).Key("quick-prompt-text").Style(style.Width(style.Percent(100)))
				})

				ui.Text(i18n.T("可用 {{target}} 代指选中的内容或当前文档；标题最多 48 字，提示词最多 8000 字。")).
					Style(style.FontSize(12), style.LineHeight(1.45), style.TextColor(pal.muted))

				canSave := func() bool {
					name := strings.TrimSpace(draft.Name)
					text := strings.TrimSpace(draft.Prompt)
					if builtin {
						if name != "" && !prefs.ValidQuickPromptName(name) {
							return false
						}
						if text != "" && !prefs.ValidQuickPromptText(text) {
							return false
						}
						cur, ok := ai.FindQuickPrompt(id)
						return ok && (cur.Name != name || cur.Prompt != text)
					}
					if !prefs.ValidQuickPromptName(name) || !prefs.ValidQuickPromptText(text) {
						return false
					}
					if id == create {
						return len(ai.EffectiveQuickPrompts()) < prefs.MaxQuickPrompts
					}
					cur, ok := ai.FindQuickPrompt(id)
					return ok && (cur.Name != name || cur.Prompt != text)
				}

				ui.Row().Style(style.Gap(8), style.Wrap(true), style.Align(style.Center), style.Padding(2, 0, 0, 0)).Children(func() {
					ui.DynamicOn(func() bool {
						a.watchModel()
						return !canSave()
					}, func(disabled bool) {
						settingsBtn(pal, "quick-prompt-save", i18n.T("保存快捷提示词"), sbtnPrimary, disabled).OnClick(func() {
							if !canSave() {
								return
							}
							draft.Name = strings.TrimSpace(draft.Name)
							draft.Prompt = strings.TrimSpace(draft.Prompt)
							list := ai.EffectiveQuickPrompts()
							if id == create {
								item := prefs.QuickPrompt{
									ID:     prefs.CustomQuickPromptPrefix + rand.Text(),
									Name:   draft.Name,
									Prompt: draft.Prompt,
								}
								list = append(list, item)
								delete(drafts, create)
								ai.SetQuickPrompts(list)
								selected.Set(item.ID)
							} else if idx := slices.IndexFunc(list, func(item prefs.QuickPrompt) bool { return item.ID == id }); idx >= 0 {
								list[idx] = prefs.QuickPrompt{ID: id, Name: draft.Name, Prompt: draft.Prompt}
								ai.SetQuickPrompts(list)
							}
							a.savePrefs()
						})
					})

					switch {
					case builtin:
						ui.DynamicOn(func() bool {
							a.watchModel()
							cur, _ := ai.FindQuickPrompt(id)
							return draft.Name == "" && draft.Prompt == "" && cur.Name == "" && cur.Prompt == ""
						}, func(disabled bool) {
							settingsBtn(pal, "quick-prompt-reset", i18n.T("恢复此项默认"), sbtnSecondary, disabled).OnClick(func() {
								draft.Name = ""
								draft.Prompt = ""
								list := ai.EffectiveQuickPrompts()
								if idx := slices.IndexFunc(list, func(item prefs.QuickPrompt) bool { return item.ID == id }); idx >= 0 {
									list[idx] = prefs.QuickPrompt{ID: id}
									ai.SetQuickPrompts(list)
								}
								a.savePrefs()
							})
						})
					case id == create:
						settingsBtn(pal, "quick-prompt-cancel", i18n.T("取消新建"), sbtnGhost, false).OnClick(func() {
							delete(drafts, create)
							selected.Set(resolveSelected(previous))
						})
					}

					if id != create {
						settingsBtn(pal, "quick-prompt-delete", i18n.T("移除快捷指令"), sbtnDanger, false).OnClick(func() {
							list := ai.EffectiveQuickPrompts()
							idx := slices.IndexFunc(list, func(item prefs.QuickPrompt) bool { return item.ID == id })
							if idx >= 0 {
								list = slices.Delete(list, idx, idx+1)
							}
							delete(drafts, id)
							ai.SetQuickPrompts(list)
							next := ""
							if len(list) > 0 {
								if idx >= len(list) {
									idx = len(list) - 1
								}
								next = list[idx].ID
							}
							selected.Set(next)
							a.savePrefs()
						})
					}
				})
			})
		})
	})
}
