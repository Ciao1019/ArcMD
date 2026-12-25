package app

import (
	"fmt"
	"sort"

	"github.com/Ciao1019/ArcMD/internal/cards"
)

const (
	cardAlbumHeaderHeight float32 = 24
	cardAlbumRowGap       float32 = 10
	cardAlbumGroupGap     float32 = 18

	cardVirtualOverscan  float32 = 360
	cardPrefetchOverscan float32 = 900
)

type cardIndexSpan struct {
	start int
	end   int
}

type cardMasonryItem struct {
	card   *cards.Card
	y      float32
	h      float32
	hasGap bool
}

type cardMasonryColumn struct {
	items  []cardMasonryItem
	totalH float32
}

type cardMasonryLayout struct {
	columns []cardMasonryColumn
	totalH  float32
}

// buildCardMasonryLayout assigns items greedily into cols equal-width columns
// using each card's exact modular height (186 compact / 285 media, 12 gap) and
// precomputes exact vertical offsets so each column can virtualize in O(log N).
func buildCardMasonryLayout(items []cards.Card, cols int) cardMasonryLayout {
	cols = max(1, cols)
	columns := make([]cardMasonryColumn, cols)
	heights := make([]float32, cols)
	// The filtered snapshot owns the immutable cards for this layout's lifetime.
	// Keep only references and positions for offscreen cards.
	for i := range columns {
		columns[i].items = make([]cardMasonryItem, 0, (len(items)+cols-1)/cols)
	}

	for index := range items {
		c := &items[index]
		best := 0
		for i := 1; i < cols; i++ {
			if heights[i] < heights[best] {
				best = i
			}
		}
		h := cardTileHeight(*c)
		y := heights[best]
		columns[best].items = append(columns[best].items, cardMasonryItem{
			card: c,
			y:    y,
			h:    h,
		})
		heights[best] = y + h + cardGridGap
	}

	var maxTotal float32
	for ci := range columns {
		col := &columns[ci]
		n := len(col.items)
		if n == 0 {
			continue
		}
		for i := 0; i < n-1; i++ {
			col.items[i].hasGap = true
		}
		last := col.items[n-1]
		col.totalH = last.y + last.h
		if col.totalH > maxTotal {
			maxTotal = col.totalH
		}
	}
	return cardMasonryLayout{columns: columns, totalH: maxTotal}
}

func (col cardMasonryColumn) visibleSpan(winTop, winBottom float32) cardIndexSpan {
	n := len(col.items)
	if n == 0 || winBottom < 0 {
		return cardIndexSpan{}
	}
	start := sort.Search(n, func(i int) bool {
		return col.items[i].y+col.items[i].h >= winTop
	})
	if start >= n {
		return cardIndexSpan{start: n, end: n}
	}
	end := start + sort.Search(n-start, func(i int) bool {
		return col.items[start+i].y > winBottom
	})
	return cardIndexSpan{start: start, end: end}
}

func (col cardMasonryColumn) spacers(span cardIndexSpan) (topH, botH float32) {
	if len(col.items) == 0 {
		return 0, 0
	}
	if span.start >= span.end {
		return col.totalH, 0
	}
	topH = col.items[span.start].y
	last := col.items[span.end-1]
	renderedEnd := last.y + last.h
	if last.hasGap {
		renderedEnd += cardGridGap
	}
	botH = max(0, col.totalH-renderedEnd)
	return topH, botH
}

func (l cardMasonryLayout) visibleCards(viewTop, viewBottom float32) []cards.Card {
	var out []cards.Card
	for _, col := range l.columns {
		vis := col.visibleSpan(viewTop, viewBottom)
		for i := vis.start; i < vis.end; i++ {
			out = append(out, *col.items[i].card)
		}
	}
	return out
}

func (l cardMasonryLayout) prefetchCandidates(viewTop, viewBottom float32) []cards.Card {
	visTop := viewTop
	visBot := viewBottom
	preTop := max(0, viewTop-cardPrefetchOverscan)
	preBot := viewBottom + cardPrefetchOverscan

	var out []cards.Card
	for _, col := range l.columns {
		pre := col.visibleSpan(preTop, preBot)
		vis := col.visibleSpan(visTop, visBot)
		for i := pre.start; i < pre.end; i++ {
			if i >= vis.start && i < vis.end {
				continue
			}
			c := col.items[i].card
			if c.CoverImage != "" {
				out = append(out, *c)
			}
		}
	}
	return out
}

type cardAlbumRow struct {
	isHeader  bool
	key       string
	groupName string
	count     int
	cards     []*cards.Card
	y         float32
	h         float32
	gapAfter  float32
}

type cardAlbumLayout struct {
	rows   []cardAlbumRow
	totalH float32
}

// buildCardAlbumLayout groups image cards by primary tag and flattens group
// headers and fixed-height tile rows into a single virtualizable vertical track.
func buildCardAlbumLayout(items []cards.Card, cols int, uncategorized string) cardAlbumLayout {
	cols = max(1, cols)
	type albumGroup struct {
		name  string
		cards []*cards.Card
	}
	byName := make(map[string]int)
	var groups []albumGroup
	for index := range items {
		c := &items[index]
		album := uncategorized
		if len(c.Tags) > 0 {
			album = c.Tags[0]
		}
		idx, ok := byName[album]
		if !ok {
			idx = len(groups)
			byName[album] = idx
			groups = append(groups, albumGroup{name: album})
		}
		groups[idx].cards = append(groups[idx].cards, c)
	}

	var rows []cardAlbumRow
	var y float32
	for gi, g := range groups {
		hasCards := len(g.cards) > 0
		headerGap := float32(0)
		if hasCards {
			headerGap = cardAlbumRowGap
		} else if gi < len(groups)-1 {
			headerGap = cardAlbumGroupGap
		}
		rows = append(rows, cardAlbumRow{
			isHeader:  true,
			key:       "album-head:" + g.name,
			groupName: g.name,
			count:     len(g.cards),
			y:         y,
			h:         cardAlbumHeaderHeight,
			gapAfter:  headerGap,
		})
		y += cardAlbumHeaderHeight + headerGap

		for i := 0; i < len(g.cards); i += cols {
			end := min(len(g.cards), i+cols)
			isLastInGroup := end >= len(g.cards)
			isLastGroup := gi == len(groups)-1
			gapAfter := cardAlbumRowGap
			if isLastInGroup {
				if isLastGroup {
					gapAfter = 0
				} else {
					gapAfter = cardAlbumGroupGap
				}
			}
			rows = append(rows, cardAlbumRow{
				key:      fmt.Sprintf("album-row:%s:%d", g.name, i/cols),
				cards:    g.cards[i:end],
				y:        y,
				h:        cardTileHeightCompact,
				gapAfter: gapAfter,
			})
			y += cardTileHeightCompact + gapAfter
		}
	}

	var totalH float32
	if len(rows) > 0 {
		last := rows[len(rows)-1]
		totalH = last.y + last.h
	}
	return cardAlbumLayout{rows: rows, totalH: totalH}
}

func (l cardAlbumLayout) visibleSpan(winTop, winBottom float32) cardIndexSpan {
	n := len(l.rows)
	if n == 0 || winBottom < 0 {
		return cardIndexSpan{}
	}
	start := sort.Search(n, func(i int) bool {
		return l.rows[i].y+l.rows[i].h >= winTop
	})
	if start >= n {
		return cardIndexSpan{start: n, end: n}
	}
	end := start + sort.Search(n-start, func(i int) bool {
		return l.rows[start+i].y > winBottom
	})
	return cardIndexSpan{start: start, end: end}
}

func (l cardAlbumLayout) spacers(span cardIndexSpan) (topH, botH float32) {
	if len(l.rows) == 0 {
		return 0, 0
	}
	if span.start >= span.end {
		return l.totalH, 0
	}
	topH = l.rows[span.start].y
	last := l.rows[span.end-1]
	renderedEnd := last.y + last.h + last.gapAfter
	botH = max(0, l.totalH-renderedEnd)
	return topH, botH
}

func (l cardAlbumLayout) visibleCards(viewTop, viewBottom float32) []cards.Card {
	vis := l.visibleSpan(viewTop, viewBottom)
	var out []cards.Card
	for i := vis.start; i < vis.end; i++ {
		if l.rows[i].isHeader {
			continue
		}
		for _, c := range l.rows[i].cards {
			out = append(out, *c)
		}
	}
	return out
}

func (l cardAlbumLayout) prefetchCandidates(viewTop, viewBottom float32) []cards.Card {
	visTop := viewTop
	visBot := viewBottom
	preTop := max(0, viewTop-cardPrefetchOverscan)
	preBot := viewBottom + cardPrefetchOverscan

	pre := l.visibleSpan(preTop, preBot)
	vis := l.visibleSpan(visTop, visBot)
	var out []cards.Card
	for i := pre.start; i < pre.end; i++ {
		if i >= vis.start && i < vis.end {
			continue
		}
		if l.rows[i].isHeader {
			continue
		}
		for _, c := range l.rows[i].cards {
			if c.CoverImage != "" {
				out = append(out, *c)
			}
		}
	}
	return out
}
