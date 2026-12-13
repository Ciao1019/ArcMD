package app

import (
	"crypto/rand"
	"fmt"
	"slices"
	"strings"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type quickPromptDrag struct {
	id string
}

type quickPromptDropHint struct {
	dragID   string
	targetID string
	after    bool
}

func quickPromptDropTargetIndex(list []prefs.QuickPrompt, dragID, targetID string, after bool) (int, bool) {
	from := slices.IndexFunc(list, func(item prefs.QuickPrompt) bool { return item.ID == dragID })
	target := slices.IndexFunc(list, func(item prefs.QuickPrompt) bool { return item.ID == targetID })
	if from < 0 || target < 0 || from == target {
		return -1, false
	}
	gap := target
	if after {
		gap++
	}
	to := gap
	if from < gap {
		to--
	}
	if to == from {
		return -1, false
	}
	return to, true
}

func settingsIconBtn(pal settingsLook, key string, icon *ui.SVG, label, tip string, disabled bool) ui.Element {
	const r float32 = 8.5
	b := ui.ButtonBase().Key(key).Style(
		style.Width(32), style.Height(32), style.Radius(r),
		style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true),
	).Focusable().Role(ui.RoleButton).Label(label).Tooltip(tip).Disabled(disabled)
	if !disabled {
		b.Style(style.Cursor(style.CursorPointer), style.Shadow(style.BoxShadow{Y: 1, Blur: 2.5, Color: pal.btnShadow}), style.Pressed(style.Shadow(style.BoxShadow{})))
	}
	paintSecondaryButton(b, pal, r, disabled)
	if disabled {
		b.Style(ui.LiveOpacity(0.45))
	}
	b.Children(func() {
		ui.Icon(icon).Style(style.FontSize(14), style.TextColor(pal.btnText))
	})
	return b
}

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
	dropHint := ui.NewSignal(quickPromptDropHint{})
	focusOrderID := ""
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
	movePrompt := func(id string, to int) {
		if ai.MoveQuickPrompt(id, to) {
			a.savePrefs()
		}
	}
	restoreDefaults := func() {
		for _, d := range drafts {
			d.Name = ""
			d.Prompt = ""
		}
		clear(drafts)
		dropHint.Set(quickPromptDropHint{})
		focusOrderID = ""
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
			index     int
			count     int
			hasCustom bool
			sig       string
		}
		ui.DynamicOn(func() toolbarState {
			a.watchModel()
			id := resolveSelected(selected.Get())
			list := ai.EffectiveQuickPrompts()
			idx := -1
			if id != create {
				idx = slices.IndexFunc(list, func(item prefs.QuickPrompt) bool { return item.ID == id })
			}
			st := toolbarState{
				id:        id,
				index:     idx,
				count:     len(list),
				hasCustom: ai.HasCustomQuickPrompts(),
				sig:       a.qaQuickPromptsSignature(),
			}
			if id == create {
				st.label = i18n.T("切换已有指令")
			} else if idx >= 0 {
				full := qaQuickPromptLabel(list[idx])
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
					if st.id != create && st.count > 1 && st.index >= 0 {
						ui.Row().Key("quick-prompt-move-group").Style(style.Gap(4), style.Align(style.Center)).Children(func() {
							settingsIconBtn(pal, "quick-prompt-move-left", iconChevronLeft, i18n.T("前移快捷指令"), i18n.T("前移一位"), st.index <= 0).OnClick(func() {
								movePrompt(st.id, st.index-1)
							})
							settingsIconBtn(pal, "quick-prompt-move-right", iconChevronRight, i18n.T("后移快捷指令"), i18n.T("后移一位"), st.index >= st.count-1).OnClick(func() {
								movePrompt(st.id, st.index+1)
							})
						})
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

			if st.count > 1 {
				items := ai.EffectiveQuickPrompts()
				ui.Column().Key("quick-prompts-order-panel").Style(
					style.Padding(8, 10), style.Gap(6), style.Radius(10),
					style.Background(pal.wellBg), style.BorderWidth(1), style.BorderColor(pal.wellRim),
				).Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
						ui.Text(i18n.T("显示顺序")).Style(style.FontSize(11.5), style.FontWeight(600), style.TextColor(pal.muted))
						ui.Spacer()
						ui.Text(i18n.T("拖动或按左右方向键调整顺序")).Style(style.FontSize(11), style.TextColor(pal.muted))
					})
					ui.Row().Key("quick-prompts-order-list").Style(style.Gap(6), style.Wrap(true), style.Align(style.Center)).Children(func() {
						for i, item := range items {
							itemID := item.ID
							pos := i
							full := qaQuickPromptLabel(item)
							short := truncateRunes(full, 14)
							active := st.id == itemID
							tip := full + "\n" + i18n.T("拖动或按左右方向键调整顺序")

							chip := ui.Row().Key("order:"+itemID).
								Role(ui.RoleButton).Focusable().
								Label(fmt.Sprintf(i18n.T("%s（第 %d 位）"), full, pos+1)).
								Tooltip(tip).
								Style(
									style.Height(28), style.Padding(0, 9), style.Gap(5), style.Radius(7.5),
									style.Align(style.Center), style.BorderWidth(1), style.Cursor(style.CursorGrab),
									style.NoShrink(true),
									style.Opacity(func() float32 {
										if dropHint.Get().dragID == itemID {
											return 0.45
										}
										return 1
									}),
								)
							if active {
								chip.Style(style.Background(pal.accentSoftBg), style.BorderColor(pal.accentSoftRim))
							} else {
								chip.Style(style.Background(pal.btnTop), style.BorderColor(pal.btnBorder), style.Hover(style.Background(pal.btnHover), style.BorderColor(pal.btnHoverBorder)))
							}
							iconColor := pal.muted
							textColor := pal.btnText
							if active {
								iconColor = pal.accent
								textColor = pal.accent
							}
							chip.Children(func() {
								ui.Icon(qaQuickPromptIcon(itemID)).Style(style.FontSize(12), style.TextColor(iconColor))
								ui.Text(short).Style(style.FontSize(12), style.FontWeight(500), style.TextColor(textColor), style.NoWrap(true))
							})
							chip.OnClick(func() {
								selected.Set(itemID)
							})
							chip.Drag(quickPromptDrag{id: itemID}).OnDragging(func(in bool) {
								if in {
									dropHint.Set(quickPromptDropHint{dragID: itemID})
								} else if dropHint.Peek().dragID == itemID {
									dropHint.Set(quickPromptDropHint{})
								}
							})
							chip.OnDragMove(func(d quickPromptDrag, at ui.Point) {
								if d.id == "" || d.id == itemID {
									return
								}
								lx, _, ok := chip.WindowToLocal(at.X, at.Y)
								if !ok {
									return
								}
								after := lx >= chip.Size().Peek().Width/2
								next := quickPromptDropHint{dragID: d.id, targetID: itemID, after: after}
								if dropHint.Peek() != next {
									dropHint.Set(next)
								}
							}).OnDragOver(func(d quickPromptDrag, in bool) {
								if !in && dropHint.Peek().targetID == itemID {
									dropHint.Set(quickPromptDropHint{dragID: d.id})
								}
							}).OnDrop(func(d quickPromptDrag, at ui.Point) {
								lx, _, ok := chip.WindowToLocal(at.X, at.Y)
								after := ok && lx >= chip.Size().Peek().Width/2
								cur := ai.EffectiveQuickPrompts()
								dropHint.Set(quickPromptDropHint{})
								if to, moved := quickPromptDropTargetIndex(cur, d.id, itemID, after); moved {
									movePrompt(d.id, to)
								}
							})
							ui.Effect(func() {
								dropHint.Get()
								chip.Repaint()
							})
							chip.DrawOver(func(p *ui.Painter, r ui.Rect) {
								h := dropHint.Peek()
								if h.targetID != itemID || h.dragID == "" || h.dragID == itemID {
									return
								}
								x := r.X - 3
								if h.after {
									x = r.X + r.W + 1
								}
								p.Fill(ui.Rect{X: x, Y: r.Y + 3, W: 2.5, H: max(0, r.H-6)}, pal.accent, 1.25)
							})
							chip.OnKey(func(e ui.KeyEvent) bool {
								if e.Mods != 0 {
									return false
								}
								switch e.Key {
								case ui.KeyLeft:
									if pos > 0 {
										focusOrderID = itemID
										movePrompt(itemID, pos-1)
									}
									return true
								case ui.KeyRight:
									if pos+1 < len(items) {
										focusOrderID = itemID
										movePrompt(itemID, pos+1)
									}
									return true
								case ui.KeyEnter, ui.KeySpace:
									selected.Set(itemID)
									return true
								}
								return false
							})
							if focusOrderID == itemID {
								chip.AutoFocus()
								focusOrderID = ""
							}
						}
					})
				})
			}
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
