package editor

import (
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/Ciao1019/ArcMD/internal/emoji"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/uimenu"
	"github.com/Ciao1019/ArcMD/internal/uiscroll"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	emojiRowH    = 32
	emojiHeaderH = 26
)

// The editor remounts overlays when focus or the paper theme changes.
// Keep the search and viewport for the lifetime of one picker session.
type emojiPickerState struct {
	tone, glyph *ui.Signal[string]
	query       *ui.Signal[string]
	selected    *ui.Signal[int]
	scroll      *ui.ScrollState
	jump        *ui.Signal[int]
}

func newEmojiPickerState(tone, glyph string) emojiPickerState {
	return emojiPickerState{tone: ui.NewSignal(tone), glyph: ui.NewSignal(glyph), query: ui.NewSignal(""), selected: ui.NewSignal(-1), scroll: ui.NewScrollState(), jump: ui.NewSignal(-1)}
}

type emojiRow struct {
	title   string
	section int
	cells   [10]*emoji.Entry
}

var emojiTabs = []struct {
	label string
	icon  *ui.SVG
}{
	{"最近使用", iconClock}, {"表情", iconSmile}, {"自然", iconEmojiSun}, {"食物", iconEmojiCoffee}, {"活动", iconEmojiTrophy},
	{"旅行", iconEmojiTruck}, {"物品", iconEmojiGift}, {"符号", iconEmojiHeart}, {"旗帜", iconEmojiFlag},
}

func emojiRows(items []*emoji.Entry, cols int) []emojiRow {
	var rows []emojiRow
	for chunk := range slices.Chunk(items, cols) {
		var row emojiRow
		copy(row.cells[:], chunk)
		rows = append(rows, row)
	}
	return rows
}

func emojiSections(recent []string, cols int) ([]emojiRow, []int) {
	groups := make([][]*emoji.Entry, len(emojiTabs))
	all := emoji.All()
	byGlyph := make(map[string]*emoji.Entry, len(all))
	for i := range all {
		e := &all[i]
		byGlyph[e.Glyph] = e
		groups[e.Group+1] = append(groups[e.Group+1], e)
	}
	for _, g := range recent {
		if e := byGlyph[g]; e != nil {
			groups[0] = append(groups[0], e)
		}
	}
	first := "最近使用"
	if len(groups[0]) == 0 {
		first = "常用"
		for _, g := range []string{"💡", "📌", "🎯", "✅", "⚠️", "🔥", "⭐", "📝", "🎉", "🚀"} {
			if e := byGlyph[g]; e != nil {
				groups[0] = append(groups[0], e)
			}
		}
	}
	var rows []emojiRow
	var starts []int
	for i, items := range groups {
		title := emojiTabs[i].label
		if i == 0 {
			title = first
		}
		starts = append(starts, len(rows))
		rows = append(rows, emojiRow{title: title})
		chunk := emojiRows(items, cols)
		for j := range chunk {
			chunk[j].section = i + 1
		}
		rows = append(rows, chunk...)
	}
	return rows, starts
}

// view keeps editor commands separate from browsing and searching.
func (state emojiPickerState) view(pal glassMenuPalette, recent []string, cols int, pick func(string), finish func(bool)) {
	sections, starts := emojiSections(recent, cols)
	query, selected, scroll := state.query, state.selected, state.scroll
	rows := ui.NewMemoFunc(func() []emojiRow {
		if strings.TrimSpace(query.Get()) == "" {
			return sections
		}
		return emojiRows(emoji.Search(query.Get()), cols)
	}, slices.Equal)

	var field *ui.TextInputElement
	ui.Row().Style(s.Height(32), s.Gap(6), s.Margin(2, 0, 0, 0)).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(6), s.Padding(0, 8), s.Radius(8), s.Background(pal.text.Alpha(.05)), s.BorderWidth(1), s.BorderColor(pal.sep)).Children(func() {
			ui.Icon(iconSearch).Style(s.FontSize(14), s.TextColor(pal.muted))
			field = uimenu.BoundTextInput(query).Placeholder(i18n.T("搜索表情符号"))
			field.Label(i18n.T("搜索表情"))
			field.Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.TextColor(pal.text), s.Background(s.Transparent), s.BorderWidth(0), s.Padding(0)).AutoFocus()
		})
		label := i18n.T("随机表情")
		ui.ButtonBase().KeepFocus().Label(label).Tooltip(label).Style(s.Width(32), s.Height(32), s.BorderWidth(1), s.BorderColor(pal.sep), s.Align(s.Center), s.Justify(s.Center), s.Radius(8), s.TextColor(pal.muted), s.Hover(s.Background(pal.highlight), s.TextColor(pal.icon)), s.Cursor(s.CursorPointer)).OnClick(func() {
			all := emoji.All()
			i := rand.IntN(len(all))
			if all[i].Glyph == state.glyph.Peek() {
				i = (i + 1) % len(all)
			}
			pick(all[i].Glyph)
		}).Children(func() { ui.Icon(iconEmojiShuffle).Style(s.FontSize(14)) })
	})
	ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
		ui.Text(i18n.T("未能找到相关表情")).Style(s.FontSize(13), s.TextColor(pal.muted), s.AlignSelf(s.Center), s.Padding(16, 0))
	})
	var list *ui.ListElement[emojiRow, emojiRow]
	// Clip the viewport, not individual cells. A recycled row can paint
	// before its measured bounds reach bindings, exposing a frame of
	// emoji through the transparent pinned heading.
	headings := make(map[string]ui.Element)
	viewport := ui.Column().Style(s.Grow(1), s.MinHeight(0))
	viewport.Children(func() {
		list = ui.List(rows.Get, func(r emojiRow) emojiRow { return r }, func(row emojiRow, r ui.ListRow) {
			if row.title != "" {
				headings[row.title] = r.Element()
				ui.OnCleanup(func() { delete(headings, row.title) })
				ui.Row().Style(s.Width(s.Fill), s.Height(emojiHeaderH), s.Align(s.Center)).Children(func() {
					ui.Text(i18n.T(row.title)).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(pal.muted))
				})
				return
			}
			ui.Row().Style(s.Width(s.Fill), s.Height(emojiRowH)).Children(func() {
				for i, item := range row.cells[:cols] {
					if item == nil {
						ui.Box().Style(s.Width(0), s.Grow(1))
						continue
					}
					name := item.Simplified
					if i18n.Traditional() {
						name = item.Traditional
					}
					if i18n.English() || name == "" {
						name = item.English
					}
					cell := ui.ButtonBase().Label(i18n.T("图标：")+item.Glyph).Tooltip(name).KeepFocus().Style(s.Grow(1), s.Width(0), s.Height(emojiRowH), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Radius(GlassMenuRowRadius))
					// Match the space picker: the current icon gets a stronger tile
					// than a hovered one. Keep the full cell as the hit target.
					isCurrent := func() bool { return state.glyph.Get() == item.Glyph }
					isCandidate := func() bool { return selected.Get() == r.Index()*cols+i }
					ui.Watch(isCurrent, func(bool, bool) { cell.Repaint() })
					ui.Watch(isCandidate, func(bool, bool) { cell.Repaint() })
					cell.Draw(func(pt *ui.Painter, box ui.Rect) {
						const size = 27.5
						tile := ui.Rect{X: box.X + (box.W-size)/2, Y: box.Y + (box.H-size)/2, W: size, H: size}
						switch {
						case isCurrent():
							pt.Fill(tile, s.Palette.Text.Alpha(.16), 5)
						case pt.Hovered() || isCandidate():
							pt.Fill(tile, s.Palette.Text.Alpha(.08), 5)
						}
					})
					cell.OnClick(func() { pick(item.Glyph) }).Children(func() {
						// Center the visible emoji ink without shifting the tile or hit target.
						ui.Text(item.Glyph).Style(s.FontSize(21), s.NoWrap(true), s.Translate(1, -0.5))
					})
				}
			})
		}).EstimatedRowHeight(emojiRowH).RowStyle(s.Padding(0, uiscroll.Gutter, 0, 0)).KeepFocus().Header(func(row emojiRow) bool { return row.title != "" })
		headerInset := func() s.Inset {
			if strings.TrimSpace(query.Get()) != "" {
				return s.Inset{}
			}
			return s.Inset{Top: emojiHeaderH}
		}
		list.Key("emoji-rows").Style(s.Grow(1), s.MinHeight(0), s.Padding(0), s.Gap(0), s.ClipInset(headerInset)).TrackScroll(scroll)
		ui.Effect(func() { list.ScrollbarInsets(s.Pad(headerInset().Top, 0, 0, 0)) })
	})
	// MyGo positions both headings during a section change. Draw only
	// the part of their text inside the reserved strip, over the glass.
	viewport.DrawOver(func(pt *ui.Painter, box ui.Rect) {
		if len(headings) == 0 {
			return
		}
		pt.Clip(ui.Rect{X: box.X, Y: box.Y, W: box.W, H: emojiHeaderH}, 0, func() {
			for title, el := range headings {
				y := el.LayoutBounds().Y
				if y >= box.Y+emojiHeaderH || y+emojiHeaderH <= box.Y {
					continue
				}
				text := pt.ShapeText(i18n.T(title), s.Of(s.FontSize(12), s.FontWeight(500)), 0)
				pt.Text(text, box.X, y+(emojiHeaderH-text.Height)/2, pal.muted)
			}
		})
	})
	// A tab press can remount the overlay or clear search results. Target
	// the new list once its sections are laid out.
	ui.AfterFrame(func() {
		if pending := state.jump.Peek(); pending >= 0 {
			list.ScrollTo(starts[pending], s.Start)
			state.jump.Set(-1)
		}
	})
	field.OnChange(func() {
		selected.Set(-1)
		if strings.TrimSpace(query.Peek()) != "" {
			selected.Set(0)
		}
		scroll.ScrollTo(0, 0)
	})
	field.OnTextKey(func(k ui.TextKey) bool {
		if k.Mods != 0 {
			return false
		}
		cur := selected.Peek()
		delta := 0
		switch k.Key {
		case ui.KeyEscape:
			finish(false)
			return true
		case ui.KeyDown:
			delta = cols
		case ui.KeyUp:
			delta = -cols
		case ui.KeyLeft, ui.KeyRight:
			if cur < 0 {
				return false
			}
			delta = 1
			if k.Key == ui.KeyLeft {
				delta = -1
			}
		default:
			return false
		}
		items := rows.Peek()
		if cur < 0 {
			first, _ := list.Visible()
			cur = first*cols - delta
			if delta < 0 {
				cur = len(items) * cols
				delta = -1
			}
		}
		for n := cur + delta; n >= 0 && n < len(items)*cols; n += delta {
			if items[n/cols].cells[n%cols] != nil {
				selected.Set(n)
				header := float32(0)
				if items[n/cols].section != 0 {
					header = emojiHeaderH
				}
				list.Reveal(n/cols, -header, emojiRowH+header)
				break
			}
		}
		return true
	})
	field.OnSubmit(func() {
		items := rows.Peek()
		n := selected.Peek()
		if n >= 0 && n < len(items)*cols {
			if entry := items[n/cols].cells[n%cols]; entry != nil {
				pick(entry.Glyph)
			}
		}
		finish(true)
	})
	ui.Box().Style(s.Height(1), s.Background(pal.sep))
	ui.Row().Style(s.Height(GlassMenuRowHeight), s.Justify(s.SpaceBetween)).Children(func() {
		for i, tab := range emojiTabs {
			label := i18n.T(sections[starts[i]].title)
			active := func() bool {
				scroll.Y() // Subscribe to scrolling. Visible uses the measured row heights.
				top, _ := list.Visible()
				return strings.TrimSpace(query.Get()) == "" && top >= starts[i] && (i+1 == len(starts) || top < starts[i+1])
			}
			ui.ButtonBase().Key(tab.label).KeepFocus().Label(label).Tooltip(label).TooltipPlacement(ui.Placement{Side: ui.SideBottom, Offset: 6}).Style(s.Width(30), s.Height(GlassMenuRowHeight), s.Radius(GlassMenuRowRadius), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(pal.parentHover)), s.When(active, s.Background(pal.highlight))).OnClick(func() {
				query.Set("")
				selected.Set(-1)
				state.jump.Set(i)
				field.Focus()
			}).Children(func() {
				ui.Icon(tab.icon).Style(s.FontSize(15), s.TextColor(pal.muted), s.When(active, s.TextColor(pal.onHighlight)))
			})
		}
	})
}
