// Adapted from mygo-native-ui/ui/mindmap (MIT); see third_party/mygo-native-ui.
// Package mindmap lays out a native multi-structure map of a document outline.
package mindmap

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Item uses an application-owned ID so insertions do not shift the selection
// or fold state. Rich nodes supply a natural size and a painter.
type Item struct {
	Image         bool
	Panel         bool // a framed rich node takes its incoming curve at the side, without an underline
	CodeBlock     bool // keep the native code surface distinct from ordinary branch labels
	ID, Text      string
	Depth         int
	Width, Height float32
	Draw          func(*ui.Painter, ui.Rect, float32)
}

type cachedLabel struct {
	text string
	fs   float32
	wt   int
	maxW float32
	w, h float32
}

type State struct {
	layoutRevision  uint64
	layoutBothSides bool
	layoutKind      LayoutKind
	layoutShape     NodeShape
	layoutSpacingX  float32
	layoutSpacingY  float32
	nodes           []node
	nodeIndex       map[string]int
	labelCache      map[string]cachedLabel
	ox, oy          float32
	spineX0         float32
	spineX1         float32
	spineY          float32
	hasSpine        bool
	revision        *ui.Signal[uint64]
	Target          ui.Rect // selected node in unscaled map coordinates
	closed          map[string]bool
	Width, Height   float32 // natural size, independent of zoom
}

type Options struct {
	LayoutRevision uint64        // nonzero while the caller can identify changes to content, theme and wrapping
	Colors         []style.Color // active ArcMD space colors; the document theme supplies readable ink
	MaxWidth       float32       // width ceiling in logical DIP, before zoom
	Pan            func(float32, float32)
	PanEnd         func()
	Locate         bool
	BothSides      bool
	Layout         LayoutKind      // optional explicit structure layout; "" falls back to BothSides
	NodeShape      NodeShape       // optional node corner/frame style: "", "rect", "pill"
	Connector      ConnectorStyle  // optional connector routing: "", "curve", "ortho", "rounded"
	SpacingX       float32         // horizontal spacing multiplier (default 1.0)
	SpacingY       float32         // vertical spacing multiplier (default 1.0)
	Monochrome     bool            // use single primary branch color instead of rainbow branches
	LineWidth      float32         // branch connector stroke multiplier (default 1.0)
	Highlights     map[string]bool // optional node IDs to highlight (e.g. search matches)
	MapTheme       *Theme          // optional mind-map theme override
	Zoom           float32
	Selected       string
	FocusID        string // optional node ID to focus once on this frame
	Reveal         bool
	Chosen         func(string)
	Navigate       func(string)                   // arrow-key spatial navigation without stealing map focus
	OnNodeKey      func(string, ui.KeyEvent) bool // XMind-style per-node keyboard shortcuts (Tab/Enter/Delete/Alt+Arrows)
	// Visible is the viewport in scaled diagram coordinates. The selected
	// node still exists offscreen when it must be revealed.
	Visible                ui.Rect
	Prepare                func(index int) bool // measure a newly visible rich node
	FoldLabel, UnfoldLabel string
	NodeMenu               func(ui.Element, string)
}

type node struct {
	kids   []int
	parent int
	// w and h are the item's size; tall is vertical subtree span, wide is horizontal subtree span.
	w, h, tall, wide           float32
	x, y                       float32
	subX0, subY0, subX1, subY1 float32
	spinePrevX, spineAnchorX   float32
	timelineMain               bool
	fishboneMain               bool
	treeChild                  bool
	descendants                int
	leaves                     int
	left                       bool
	dir                        nodeDir
	branch                     int
	shown                      bool
}

func labelFont(t *ui.Theme, i int, items []Item) (float32, int) {
	if i == len(items) {
		return t.FontSize + 3, 650
	}
	if items[i].Depth == 0 {
		return t.FontSize, 600
	}
	return t.FontSize, 400
}

// HasFolded reports whether any current branch with children is folded.
func (s *State) HasFolded() bool {
	if len(s.closed) == 0 {
		return false
	}
	n := len(s.nodes) - 1
	for id := range s.closed {
		if idx, ok := s.nodeIndex[id]; ok && idx >= 0 && idx < n && len(s.nodes[idx].kids) > 0 {
			return true
		}
	}
	return false
}

// HasFoldable reports whether the current map contains any collapsible branch.
func (s *State) HasFoldable() bool {
	n := len(s.nodes) - 1
	for i := 0; i < n; i++ {
		if len(s.nodes[i].kids) > 0 {
			return true
		}
	}
	return false
}

// UnfoldAll opens every folded branch in the map.
func (s *State) UnfoldAll() {
	if len(s.closed) == 0 {
		return
	}
	clear(s.closed)
	s.invalidate()
}

// HasChildren reports whether the node with id currently has child nodes.
func (s *State) HasChildren(id string) bool {
	idx, ok := s.nodeIndex[id]
	return ok && idx >= 0 && idx < len(s.nodes) && len(s.nodes[idx].kids) > 0
}

// IsFolded reports whether the node with id is currently folded.
func (s *State) IsFolded(id string) bool {
	return id != "" && s.closed[id]
}

// SetFolded folds or unfolds a single node by id.
func (s *State) SetFolded(id string, folded bool) {
	if id == "" {
		return
	}
	if folded {
		if s.closed == nil {
			s.closed = map[string]bool{}
		}
		if s.closed[id] {
			return
		}
		s.closed[id] = true
	} else {
		if !s.closed[id] {
			return
		}
		delete(s.closed, id)
	}
	s.invalidate()
}

// HasFoldableDescendant reports whether any descendant of id has children.
func (s *State) HasFoldableDescendant(id string) bool {
	idx, ok := s.nodeIndex[id]
	if !ok || idx < 0 || idx >= len(s.nodes) {
		return false
	}
	var walk func(i int) bool
	walk = func(i int) bool {
		for _, k := range s.nodes[i].kids {
			if len(s.nodes[k].kids) > 0 || walk(k) {
				return true
			}
		}
		return false
	}
	return walk(idx)
}

// HasFoldedDescendant reports whether any descendant of id is currently folded.
func (s *State) HasFoldedDescendant(items []Item, id string) bool {
	if len(s.closed) == 0 {
		return false
	}
	idx, ok := s.nodeIndex[id]
	if !ok || idx < 0 || idx >= len(s.nodes) {
		return false
	}
	n := len(items)
	var walk func(i int) bool
	walk = func(i int) bool {
		for _, k := range s.nodes[i].kids {
			if k < n && len(s.nodes[k].kids) > 0 && s.closed[items[k].ID] {
				return true
			}
			if walk(k) {
				return true
			}
		}
		return false
	}
	return walk(idx)
}

// FoldSubtree folds or unfolds all collapsible descendants of id. When
// unfolding, id itself is also unfolded so its subtree becomes visible.
func (s *State) FoldSubtree(items []Item, id string, folded bool) {
	idx, ok := s.nodeIndex[id]
	if !ok || idx < 0 || idx >= len(s.nodes) {
		return
	}
	if folded && s.closed == nil {
		s.closed = map[string]bool{}
	}
	n := len(items)
	if !folded && idx < n {
		delete(s.closed, items[idx].ID)
	}
	var walk func(i int)
	walk = func(i int) {
		for _, k := range s.nodes[i].kids {
			if k < n && len(s.nodes[k].kids) > 0 {
				if folded {
					s.closed[items[k].ID] = true
				} else {
					delete(s.closed, items[k].ID)
				}
			}
			walk(k)
		}
	}
	walk(idx)
	s.invalidate()
}

// ShowDepth expands the map up to maxDepth levels (1 shows top-level branches
// folded, 2 shows two levels, etc.; maxDepth <= 0 unfolds everything).
func (s *State) ShowDepth(items []Item, maxDepth int) {
	if maxDepth <= 0 {
		s.UnfoldAll()
		return
	}
	if s.closed == nil {
		s.closed = map[string]bool{}
	}
	clear(s.closed)
	s.CollapseBranches(items, maxDepth-1, "")
}

// CollapseBranches folds nodes at Depth >= minDepth that have children, while
// keeping ancestors of keepAncestorOf open so the active selection stays visible.
func (s *State) CollapseBranches(items []Item, minDepth int, keepAncestorOf string) {
	if s.closed == nil {
		s.closed = map[string]bool{}
	}
	n := len(items)
	if n == 0 {
		return
	}
	parent := make([]int, n)
	hasKids := make([]bool, n)
	var stack []int
	for i, it := range items {
		for len(stack) > 0 && items[stack[len(stack)-1]].Depth >= it.Depth {
			stack = stack[:len(stack)-1]
		}
		p := -1
		if len(stack) > 0 {
			p = stack[len(stack)-1]
			hasKids[p] = true
		}
		parent[i] = p
		stack = append(stack, i)
	}
	for i, it := range items {
		if hasKids[i] && it.Depth >= minDepth {
			s.closed[it.ID] = true
		}
	}
	if keepAncestorOf != "" {
		for i, it := range items {
			if it.ID == keepAncestorOf {
				for p := parent[i]; p >= 0; p = parent[p] {
					delete(s.closed, items[p].ID)
				}
				break
			}
		}
	}
	s.invalidate()
}

func (s *State) hasClosedAncestor(items []Item, id string) bool {
	if len(s.closed) == 0 || id == "" {
		return false
	}
	idx, ok := s.nodeIndex[id]
	if !ok || idx < 0 || idx >= len(s.nodes) {
		return false
	}
	n := len(items)
	for p := s.nodes[idx].parent; p >= 0 && p < len(s.nodes); p = s.nodes[p].parent {
		if p < n && s.closed[items[p].ID] {
			return true
		}
	}
	return false
}

// invalidate notifies mounted maps after a change to the visible tree.
func (s *State) invalidate() {
	s.layoutRevision = 0
	if s.revision != nil {
		s.revision.Set(s.revision.Peek() + 1)
	}
}

func useUnderlineLeaf(shape NodeShape, item Item) bool {
	return shape == ShapeDefault && item.Depth > 0 && !item.Panel
}

func (s *State) layout(rootItem Item, items []Item, o Options) {
	c := ui.Current()
	t := ui.Untrack(func() *ui.Theme { return c.Theme() })
	if s.closed == nil {
		s.closed = map[string]bool{}
	}
	if s.labelCache == nil {
		s.labelCache = make(map[string]cachedLabel, len(items)+1)
	}
	sx, sy := o.EffectiveSpacing()
	layoutKind := o.EffectiveLayout()
	shape := o.NodeShape

	gapX, gapY, pad := t.Space(5.5)*sx, t.Space(.75)*sy, t.Space(2)
	mainGapX, mainGapY := t.Space(8)*sx, t.Space(1.5)*sy
	if shape == ShapeRect || shape == ShapePill {
		gapX = t.Space(6.8) * sx
		mainGapX = t.Space(9.2) * sx
		gapY = max(gapY, t.Space(1.35)*sy)
	}
	orgGapX := t.Space(3.2) * sx
	orgGapY := t.Space(7.5) * sy
	orgMainGapY := t.Space(9.0) * sy

	title := rootItem.Text
	padX, padY := t.Space(.75), t.Space(.5)
	// The title is node n, after the items.
	n := len(items)
	nodes := make([]node, n+1)
	nodes[n].parent = -1
	nodeIndex := make(map[string]int, n+1)
	nodeIndex[rootItem.ID] = n
	var stack []int
	for i, it := range items {
		for len(stack) > 0 && items[stack[len(stack)-1]].Depth >= it.Depth {
			stack = stack[:len(stack)-1]
		}
		parent := n
		if len(stack) > 0 {
			parent = stack[len(stack)-1]
		}
		nodes[i].parent = parent
		nodes[parent].kids = append(nodes[parent].kids, i)
		nodeIndex[it.ID] = i
		if o.Reveal && it.ID == o.Selected {
			for _, ancestor := range stack {
				delete(s.closed, items[ancestor].ID)
			}
		}
		stack = append(stack, i)
	}
	for i := range nodes {
		text := title
		if i < n {
			text = items[i].Text
		}
		fs, wt := labelFont(t, i, items)
		item := rootItem
		if i < n {
			item = items[i]
		}
		w, h := item.Width, item.Height
		if item.Draw == nil {
			if cl, ok := s.labelCache[item.ID]; ok && cl.text == text && cl.fs == fs && cl.wt == wt && cl.maxW == o.MaxWidth {
				w, h = cl.w, cl.h
			} else {
				font := style.Of(style.FontSize(fs), style.FontWeight(style.Weight(wt)))
				label := c.ShapeText(text, font, o.MaxWidth)
				w, h = label.Width, label.Height
				if o.MaxWidth > 0 {
					w = min(w, o.MaxWidth)
				}
				s.labelCache[item.ID] = cachedLabel{text: text, fs: fs, wt: wt, maxW: o.MaxWidth, w: w, h: h}
			}
		}
		px, py := padX, padY
		if i == n {
			px, py = t.Space(3.75), t.Space(2)
			if shape == ShapePill {
				px = t.Space(4.25)
			}
		} else if item.Image {
			px, py = 0, 0
		} else if items[i].Depth == 0 && !item.Panel {
			px, py = t.Space(2.5), t.Space(1.25)
			if shape == ShapePill {
				px = t.Space(3.0)
			}
		} else if !item.Panel && (shape == ShapeRect || shape == ShapePill) {
			px, py = t.Space(1.85), t.Space(.95)
			if shape == ShapePill {
				px = t.Space(2.35)
			}
		}
		nodes[i].w, nodes[i].h = max(w, t.Space(4))+2*px, h+2*py
	}
	if len(s.labelCache) > len(nodes)*2+64 {
		for id := range s.labelCache {
			if _, ok := nodeIndex[id]; !ok {
				delete(s.labelCache, id)
			}
		}
	}

	// Compute vertical subtree height (tall), horizontal subtree width (wide),
	// descendant count, and leaf weight in one bottom-up pass.
	var measure func(i int)
	measure = func(i int) {
		nd := &nodes[i]
		nd.tall = nd.h
		nd.wide = nd.w
		if i < n && items[i].CodeBlock {
			nd.tall += 2 * t.Space(2)
		}
		closed := i < n && s.closed[items[i].ID]
		var sumH, sumW float32
		for k, j := range nd.kids {
			measure(j)
			nd.descendants += 1 + nodes[j].descendants
			nd.leaves += nodes[j].leaves
			if !closed {
				if k > 0 {
					sumH += gapY
					sumW += orgGapX
				}
				sumH += nodes[j].tall
				sumW += nodes[j].wide
			}
		}
		nd.leaves = max(1, nd.leaves)
		if !closed {
			nd.tall = max(nd.tall, sumH)
			nd.wide = max(nd.wide, sumW)
		}
	}

	root := &nodes[n]
	total := 0
	for k, j := range root.kids {
		measure(j)
		nodes[j].branch = k
		total += nodes[j].leaves
	}

	s.hasSpine = false
	s.spineX0, s.spineX1, s.spineY = 0, 0, 0

	// Horizontal subtree placement (used by MindMap, LogicRight, LogicLeft).
	var placeHorizontal func(i int, x, y float32, left bool, branch int)
	placeHorizontal = func(i int, x, y float32, left bool, branch int) {
		nd := &nodes[i]
		nd.left, nd.branch, nd.shown = left, branch, true
		if left {
			nd.dir = dirLeft
		} else {
			nd.dir = dirRight
		}
		nd.y = y - nd.h/2
		nd.x = x
		if left {
			nd.x = x - nd.w
		}
		nd.subX0, nd.subY0 = nd.x-4, nd.y-4
		nd.subX1, nd.subY1 = nd.x+nd.w+4, nd.y+nd.h+4
		if len(nd.kids) > 0 {
			if left {
				nd.subX0 -= 28
			} else {
				nd.subX1 += 28
			}
		}
		if s.closed[items[i].ID] {
			return
		}
		next := x + nd.w + gapX
		if left {
			next = x - nd.w - gapX
		}
		stackKids(nodes, nd.kids, next, y, gapY, left, branch, placeHorizontal)
		for _, j := range nd.kids {
			kid := &nodes[j]
			nd.subX0 = min(nd.subX0, kid.subX0)
			nd.subY0 = min(nd.subY0, kid.subY0)
			nd.subX1 = max(nd.subX1, kid.subX1)
			nd.subY1 = max(nd.subY1, kid.subY1)
		}
	}

	// Vertical subtree placement (used by OrgDown, OrgUp, and Timeline milestones).
	var placeVertical func(i int, cx, edgeY float32, up bool, branch int)
	placeVertical = func(i int, cx, edgeY float32, up bool, branch int) {
		nd := &nodes[i]
		nd.branch, nd.shown = branch, true
		nd.left = false
		if up {
			nd.dir = dirUp
			nd.y = edgeY - nd.h
		} else {
			nd.dir = dirDown
			nd.y = edgeY
		}
		nd.x = cx - nd.w/2
		nd.subX0, nd.subY0 = nd.x-4, nd.y-4
		nd.subX1, nd.subY1 = nd.x+nd.w+4, nd.y+nd.h+4
		if len(nd.kids) > 0 {
			if up {
				nd.subY0 -= 24
			} else {
				nd.subY1 += 24
			}
		}
		if s.closed[items[i].ID] {
			return
		}
		nextEdgeY := nd.y + nd.h + orgGapY
		if up {
			nextEdgeY = nd.y - orgGapY
		}
		stackKidsHorizontal(nodes, nd.kids, cx, nextEdgeY, orgGapX, up, branch, placeVertical)
		for _, j := range nd.kids {
			kid := &nodes[j]
			nd.subX0 = min(nd.subX0, kid.subX0)
			nd.subY0 = min(nd.subY0, kid.subY0)
			nd.subX1 = max(nd.subX1, kid.subX1)
			nd.subY1 = max(nd.subY1, kid.subY1)
		}
	}

	root.shown = true
	switch layoutKind {
	case LayoutMindMap, LayoutLogicRight, LayoutLogicLeft:
		var right, left []int
		switch layoutKind {
		case LayoutLogicRight:
			right = root.kids
		case LayoutLogicLeft:
			left = root.kids
		case LayoutMindMap:
			acc := 0
			for k, j := range root.kids {
				w := nodes[j].leaves
				if len(left) == 0 && (k == 0 || 2*acc+w <= total) {
					right = append(right, j)
					acc += w
				} else {
					left = append(left, j)
				}
			}
		}
		root.x, root.y = -root.w/2, -root.h/2
		root.subX0, root.subY0 = root.x-4, root.y-4
		root.subX1, root.subY1 = root.x+root.w+4, root.y+root.h+4
		stackKids(nodes, right, root.w/2+mainGapX, 0, mainGapY, false, -1, placeHorizontal)
		stackKids(nodes, left, -root.w/2-mainGapX, 0, mainGapY, true, -1, placeHorizontal)

	case LayoutOrgDown:
		root.dir = dirDown
		root.x, root.y = -root.w/2, 0
		root.subX0, root.subY0 = root.x-4, root.y-4
		root.subX1, root.subY1 = root.x+root.w+4, root.y+root.h+4
		stackKidsHorizontal(nodes, root.kids, 0, root.y+root.h+orgMainGapY, orgGapX, false, -1, placeVertical)

	case LayoutOrgUp:
		root.dir = dirUp
		root.x, root.y = -root.w/2, 0
		root.subX0, root.subY0 = root.x-4, root.y-4
		root.subX1, root.subY1 = root.x+root.w+4, root.y+root.h+4
		stackKidsHorizontal(nodes, root.kids, 0, root.y-orgMainGapY, orgGapX, true, -1, placeVertical)

	case LayoutTimeline:
		root.dir = dirRight
		root.x, root.y = 0, -root.h/2
		root.subX0, root.subY0 = root.x-4, root.y-4
		root.subX1, root.subY1 = root.x+root.w+4, root.y+root.h+4
		spineGapY := max(t.Space(6.5)*sy, root.h*0.55+t.Space(3.5)*sy)
		minStep := max(t.Space(9)*sx, float32(44)*sx)
		topRight := root.w + mainGapX*0.55
		botRight := root.w + mainGapX*0.55
		prevAnchor := root.w
		s.spineX0 = root.x + root.w
		s.spineY = 0
		for k, j := range root.kids {
			up := k%2 == 0
			halfW := nodes[j].wide / 2
			sideEdge := botRight
			if up {
				sideEdge = topRight
			}
			minAnchor := sideEdge + orgGapX + halfW
			anchorX := max(prevAnchor+minStep, minAnchor)
			nodes[j].timelineMain = true
			nodes[j].spinePrevX = prevAnchor
			nodes[j].spineAnchorX = anchorX
			if up {
				placeVertical(j, anchorX, -spineGapY, true, nodes[j].branch)
				topRight = max(topRight, nodes[j].subX1)
			} else {
				placeVertical(j, anchorX, spineGapY, false, nodes[j].branch)
				botRight = max(botRight, nodes[j].subX1)
			}
			prevAnchor = anchorX
		}
		if len(root.kids) > 0 {
			s.hasSpine = true
			s.spineX1 = prevAnchor
		}

	case LayoutFishbone:
		root.dir = dirRight
		root.x, root.y = 0, -root.h/2
		root.subX0, root.subY0 = root.x-4, root.y-4
		root.subX1, root.subY1 = root.x+root.w+4, root.y+root.h+4
		spineGapY := max(t.Space(7)*sy, root.h*0.65+t.Space(4)*sy)
		ribLean := max(t.Space(5)*sx, float32(22)*sx)
		minStep := max(t.Space(10)*sx, float32(48)*sx)
		topRight := root.w + mainGapX*0.6
		botRight := root.w + mainGapX*0.6
		prevAnchor := root.w
		s.spineX0 = root.x + root.w
		s.spineY = 0
		for k, j := range root.kids {
			up := k%2 == 0
			sideEdge := botRight
			if up {
				sideEdge = topRight
			}
			anchorX := max(prevAnchor+minStep, sideEdge+mainGapX*0.65-ribLean)
			tipX := anchorX + ribLean
			subTall := nodes[j].tall
			var cy float32
			if up {
				cy = -spineGapY - subTall/2
			} else {
				cy = spineGapY + subTall/2
			}
			nodes[j].fishboneMain = true
			nodes[j].spinePrevX = prevAnchor
			nodes[j].spineAnchorX = anchorX
			placeHorizontal(j, tipX, cy, false, nodes[j].branch)
			if up {
				topRight = max(topRight, nodes[j].subX1)
			} else {
				botRight = max(botRight, nodes[j].subX1)
			}
			prevAnchor = anchorX
		}
		if len(root.kids) > 0 {
			s.hasSpine = true
			s.spineX1 = max(prevAnchor+ribLean*0.5, max(topRight, botRight)*0.35+prevAnchor*0.65)
		}

	case LayoutTree:
		root.dir = dirRight
		root.x, root.y = 0, 0
		root.subX0, root.subY0 = root.x-4, root.y-4
		root.subX1, root.subY1 = root.x+root.w+4, root.y+root.h+4
		treeIndent := max(t.Space(7)*sx, float32(28)*sx)
		treeGapY := max(t.Space(1.6)*sy, float32(8)*sy)
		curY := root.y + root.h + max(t.Space(2.5)*sy, float32(12)*sy)
		var placeTree func(i int, x float32, branch int)
		placeTree = func(i int, x float32, branch int) {
			nd := &nodes[i]
			nd.shown = true
			nd.dir = dirRight
			nd.left = false
			nd.branch = branch
			nd.treeChild = true
			nd.x = x
			nd.y = curY
			nd.subX0, nd.subY0 = nd.x-4, nd.y-4
			nd.subX1, nd.subY1 = nd.x+nd.w+4, nd.y+nd.h+4
			if len(nd.kids) > 0 {
				nd.subX1 += 28
			}
			curY += nd.h + treeGapY
			if s.closed[items[i].ID] {
				return
			}
			for _, j := range nd.kids {
				placeTree(j, x+treeIndent, branch)
				kid := &nodes[j]
				nd.subX0 = min(nd.subX0, kid.subX0)
				nd.subY0 = min(nd.subY0, kid.subY0)
				nd.subX1 = max(nd.subX1, kid.subX1)
				nd.subY1 = max(nd.subY1, kid.subY1)
			}
		}
		for _, j := range root.kids {
			placeTree(j, root.x+treeIndent, nodes[j].branch)
		}
	}

	for _, j := range root.kids {
		kid := &nodes[j]
		root.subX0 = min(root.subX0, kid.subX0)
		root.subY0 = min(root.subY0, kid.subY0)
		root.subX1 = max(root.subX1, kid.subX1)
		root.subY1 = max(root.subY1, kid.subY1)
	}

	minX, minY, maxX, maxY := root.subX0+4, root.subY0+4, root.subX1-4, root.subY1-4
	if minX > root.x {
		minX = root.x
	}
	if minY > root.y {
		minY = root.y
	}
	if maxX < root.x+root.w {
		maxX = root.x + root.w
	}
	if maxY < root.y+root.h {
		maxY = root.y + root.h
	}
	ox, oy := pad-minX, pad-minY
	s.Width, s.Height = maxX-minX+2*pad, maxY-minY+2*pad
	s.nodes, s.nodeIndex, s.ox, s.oy = nodes, nodeIndex, ox, oy
	s.layoutRevision, s.layoutBothSides = o.LayoutRevision, o.BothSides
	s.layoutKind, s.layoutShape = layoutKind, shape
	s.layoutSpacingX, s.layoutSpacingY = sx, sy
}

func (s *State) hitTest(items []Item, x, y, slack float32) string {
	nodes := s.nodes
	n := len(items)
	if len(nodes) != n+1 {
		return ""
	}
	var walk func(i int) string
	walk = func(i int) string {
		nd := &nodes[i]
		if !nd.shown {
			return ""
		}
		if x < nd.subX0-slack || x > nd.subX1+slack || y < nd.subY0-slack || y > nd.subY1+slack {
			return ""
		}
		if i < n && x >= nd.x-slack && x <= nd.x+nd.w+slack && y >= nd.y-slack && y <= nd.y+nd.h+slack {
			return items[i].ID
		}
		if i < n && s.closed[items[i].ID] {
			return ""
		}
		for _, j := range nd.kids {
			if hit := walk(j); hit != "" {
				return hit
			}
		}
		return ""
	}
	return walk(n)
}

func navSibling(nodes []node, items []Item, i, dir int) string {
	n := len(items)
	if i == n {
		kids := nodes[n].kids
		if len(kids) == 0 {
			return ""
		}
		if dir < 0 {
			return items[kids[len(kids)-1]].ID
		}
		return items[kids[0]].ID
	}
	nd := &nodes[i]
	if nd.parent >= 0 && nd.parent < len(nodes) {
		kids := nodes[nd.parent].kids
		pos := -1
		var sameDir []int
		for _, k := range kids {
			if nodes[k].shown && (nodes[k].dir == nd.dir || nodes[k].timelineMain && nd.timelineMain) {
				if k == i {
					pos = len(sameDir)
				}
				sameDir = append(sameDir, k)
			}
		}
		if pos >= 0 {
			next := pos + dir
			if next >= 0 && next < len(sameDir) {
				return items[sameDir[next]].ID
			}
		}
	}
	return ""
}

func navVerticalTarget(nodes []node, items []Item, i, dir int) string {
	if hit := navSibling(nodes, items, i, dir); hit != "" {
		return hit
	}
	n := len(items)
	if i == n {
		return ""
	}
	nd := &nodes[i]
	best := -1
	var bestY float32
	for k := 0; k < n; k++ {
		if k == i || !nodes[k].shown || nodes[k].left != nd.left {
			continue
		}
		ky := nodes[k].y + nodes[k].h/2
		curY := nd.y + nd.h/2
		if dir < 0 && ky < curY-1 {
			if best < 0 || ky > bestY {
				best, bestY = k, ky
			}
		} else if dir > 0 && ky > curY+1 {
			if best < 0 || ky < bestY {
				best, bestY = k, ky
			}
		}
	}
	if best >= 0 {
		return items[best].ID
	}
	return ""
}

func navHorizontalTarget(nodes []node, items []Item, i, dir int) string {
	if hit := navSibling(nodes, items, i, dir); hit != "" {
		return hit
	}
	n := len(items)
	if i == n {
		return ""
	}
	nd := &nodes[i]
	best := -1
	var bestX float32
	for k := 0; k < n; k++ {
		if k == i || !nodes[k].shown || nodes[k].dir != nd.dir {
			continue
		}
		kx := nodes[k].x + nodes[k].w/2
		curX := nd.x + nd.w/2
		if dir < 0 && kx < curX-1 {
			if best < 0 || kx > bestX {
				best, bestX = k, kx
			}
		} else if dir > 0 && kx > curX+1 {
			if best < 0 || kx < bestX {
				best, bestX = k, kx
			}
		}
	}
	if best >= 0 {
		return items[best].ID
	}
	return ""
}

// View reuses unscaled geometry while panning and zooming.
func View(s *State, rootItem Item, items []Item, o Options) ui.Element {
	c := ui.Current()
	if s.revision == nil {
		s.revision = ui.NewSignal(uint64(0))
	}
	type mapKey struct {
		rev  uint64
		dark bool
	}
	return ui.Box().Style(style.NoShrink(true)).Children(func() {
		ui.DynamicOn(func() mapKey { return mapKey{s.revision.Get(), c.Theme().Dark} }, func(mapKey) {
			buildMap(s, rootItem, items, o)
		})
	})
}

func buildMap(s *State, rootItem Item, items []Item, o Options) {
	c := ui.Current()
	effLayout := o.EffectiveLayout()
	effSX, effSY := o.EffectiveSpacing()
	if o.LayoutRevision == 0 ||
		o.LayoutRevision != s.layoutRevision ||
		s.layoutBothSides != o.BothSides ||
		s.layoutKind != effLayout ||
		s.layoutShape != o.NodeShape ||
		s.layoutSpacingX != effSX ||
		s.layoutSpacingY != effSY ||
		len(s.nodes) != len(items)+1 ||
		(o.Reveal && s.hasClosedAncestor(items, o.Selected)) {
		s.layout(rootItem, items, o)
	}
	t := ui.Untrack(func() *ui.Theme { return c.Theme() })
	nodes, ox, oy := s.nodes, s.ox, s.oy
	n, title := len(items), rootItem.Text
	shape := o.NodeShape
	connStyle := o.EffectiveConnector()
	bgCol := effectiveBackground(t, o)
	textCol := effectiveText(t, o)
	surfaceCol := effectiveSurface(t, o)
	borderCol := effectiveBorder(t, o)
	rootFill, rootText := effectiveRootColors(t, o)

	z := o.Zoom
	if z <= 0 {
		z = 1
	}
	if o.Selected != "" {
		if idx, ok := s.nodeIndex[o.Selected]; ok && idx >= 0 && idx < len(nodes) && nodes[idx].shown {
			nd := nodes[idx]
			s.Target = ui.Rect{X: ox + nd.x, Y: oy + nd.y, W: nd.w, H: nd.h}
		}
	}
	visible := func(x0, y0, x1, y1 float32) bool {
		v := o.Visible
		return v.W <= 0 || v.H <= 0 || ((min(x0, x1)+ox)*z <= v.X+v.W+36 && (max(x0, x1)+ox)*z >= v.X-36 && (min(y0, y1)+oy)*z <= v.Y+v.H+36 && (max(y0, y1)+oy)*z >= v.Y-36)
	}
	box := ui.Box().Style(style.Width(s.Width), style.Height(s.Height), style.Origin(0, 0), style.Scale(z), style.NoShrink(true))
	if o.Chosen != nil && z < .32 {
		var at ui.Point
		box.OnPointer(func(ev ui.PointerEvent) {
			at = ui.Point{X: ev.X, Y: ev.Y}
		}).OnClick(func() {
			if hit := s.hitTest(items, at.X-ox, at.Y-oy, 4/max(.1, z)); hit != "" {
				o.Chosen(hit)
			}
		})
	}

	cornerR := t.Space(2.25)
	lwScale := o.EffectiveLineWidth()
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if s.hasSpine && visible(s.spineX0, s.spineY-4, s.spineX1, s.spineY+4) {
			spineCol := bgCol.Mix(branchInkFor(t, o, 0), .68)
			spineCol.A = 255
			p.Line(r.X+ox+s.spineX0, r.Y+oy+s.spineY, r.X+ox+s.spineX1, r.Y+oy+s.spineY, 2.0*lwScale, spineCol)
		}
		var drawBranch func(i int)
		drawBranch = func(i int) {
			nd := nodes[i]
			if !nd.shown || !visible(nd.subX0, nd.subY0, nd.subX1, nd.subY1) {
				return
			}
			item := rootItem
			if i < n {
				item = items[i]
			}
			selected := o.Selected != "" && item.ID == o.Selected
			lod := z < 0.32 && nd.h*z < 9 && !selected && i < n && item.Depth > 0 && !item.Image
			if lod {
				if visible(nd.x, nd.y, nd.x+nd.w, nd.y+nd.h) {
					ink := branchInkFor(t, o, nd.branch).Alpha(.55)
					if item.CodeBlock {
						ink = textCol.Alpha(.28)
					}
					p.Fill(ui.Rect{X: r.X + ox + nd.x, Y: r.Y + oy + nd.y, W: nd.w, H: nd.h}, ink, min(nd.h/2, 4))
				}
			} else if i < n && useUnderlineLeaf(shape, item) && visible(nd.x, nd.y+nd.h, nd.x+nd.w, nd.y+nd.h) {
				x, y := r.X+ox+nd.x, r.Y+oy+nd.y+nd.h
				p.Line(x, y, x+nd.w, y, .85, branchInkFor(t, o, nd.branch).Alpha(.42))
			}
			if i < n && s.closed[item.ID] {
				return
			}
			for _, j := range nd.kids {
				kid := nodes[j]
				col := bgCol.Mix(branchInkFor(t, o, kid.branch), .72)
				col.A = 255
				width := float32(1.75) * lwScale
				if i < n {
					width = 1.15 * lwScale
				}
				if kid.timelineMain {
					targetY := kid.y
					if kid.dir == dirUp {
						targetY = kid.y + kid.h
					}
					if visible(kid.spinePrevX, s.spineY, kid.spineAnchorX, targetY) {
						pts := timelineStemPolyline(r.X+ox+kid.spinePrevX, r.X+ox+kid.spineAnchorX, r.Y+oy+s.spineY, r.Y+oy+targetY, connStyle, cornerR)
						p.StrokePolyline(pts, width, col)
						dotR := float32(3.0)
						p.Fill(ui.Rect{X: r.X + ox + kid.spineAnchorX - dotR, Y: r.Y + oy + s.spineY - dotR, W: dotR * 2, H: dotR * 2}, col, dotR)
					}
					drawBranch(j)
					continue
				}
				if kid.fishboneMain {
					targetX := kid.x
					targetY := kid.y + kid.h/2
					if visible(kid.spineAnchorX, s.spineY, targetX, targetY) {
						pts := fishboneRibPolyline(r.X+ox+kid.spineAnchorX, r.Y+oy+s.spineY, r.X+ox+targetX, r.Y+oy+targetY, connStyle, cornerR)
						p.StrokePolyline(pts, width, col)
						dotR := float32(3.0)
						p.Fill(ui.Rect{X: r.X + ox + kid.spineAnchorX - dotR, Y: r.Y + oy + s.spineY - dotR, W: dotR * 2, H: dotR * 2}, col, dotR)
					}
					drawBranch(j)
					continue
				}
				if kid.treeChild {
					trunkX := nd.x + min(float32(14), nd.w*0.25)
					x0, y0 := trunkX, nd.y+nd.h
					x1, y1 := kid.x, kid.y+kid.h/2
					if visible(x0, y0, x1, y1) {
						pts := treeElbowPolyline(r.X+ox+x0, r.Y+oy+y0, r.X+ox+x1, r.Y+oy+y1, connStyle, cornerR)
						p.StrokePolyline(pts, width, col)
					}
					drawBranch(j)
					continue
				}

				vertical := kid.dir == dirDown || kid.dir == dirUp
				var x0, y0, x1, y1 float32
				if vertical {
					x0 = nd.x + nd.w/2
					x1 = kid.x + kid.w/2
					if kid.dir == dirDown {
						y0, y1 = nd.y+nd.h, kid.y
					} else {
						y0, y1 = nd.y, kid.y+kid.h
					}
				} else {
					x0, x1 = nd.x+nd.w, kid.x
					if kid.left {
						x0, x1 = nd.x, kid.x+kid.w
					}
					y0, y1 = nd.y+nd.h/2, kid.y+kid.h/2
					if i < n && useUnderlineLeaf(shape, item) {
						y0 = nd.y + nd.h
					}
					if useUnderlineLeaf(shape, items[j]) {
						y1 = kid.y + kid.h
					}
				}
				if visible(x0, y0, x1, y1) {
					px0, py0, px1, py1 := r.X+ox+x0, r.Y+oy+y0, r.X+ox+x1, r.Y+oy+y1
					pts := connectorPolyline(px0, py0, px1, py1, vertical, connStyle, cornerR)
					p.StrokePolyline(pts, width, col)
				}
				drawBranch(j)
			}
		}
		drawBranch(n)
	})

	var revealPath map[int]bool
	if (o.Reveal || o.Locate) && o.Selected != "" {
		if idx, ok := s.nodeIndex[o.Selected]; ok {
			revealPath = map[int]bool{}
			for p := idx; p >= 0 && p < len(nodes); p = nodes[p].parent {
				revealPath[p] = true
			}
		}
	}

	box.Children(func() {
		var buildBranch func(i int)
		buildBranch = func(i int) {
			nd := nodes[i]
			if !nd.shown {
				return
			}
			onPath := revealPath[i]
			if !onPath && !visible(nd.subX0, nd.subY0, nd.subX1, nd.subY1) {
				return
			}
			text := title
			item := rootItem
			if i < n {
				item = items[i]
				text = item.Text
			}
			selected := o.Selected != "" && item.ID == o.Selected
			inView := visible(nd.x, nd.y, nd.x+nd.w, nd.y+nd.h) || ((o.Reveal || o.Locate) && selected)
			lod := z < 0.32 && nd.h*z < 9 && !selected && i < n && item.Depth > 0 && !item.Image
			if inView && !lod {
				fs, wt := labelFont(t, i, items)
				if i < n && item.Draw != nil && o.Prepare != nil && o.Prepare(i) {
					c.After(0, s.invalidate)
				}
				el := ui.ButtonBase().Key(item.ID).Style(style.Position(style.Absolute), style.Left(ox+nd.x), style.Top(oy+nd.y), style.Justify(style.Center), style.Align(style.Center), style.Width(nd.w), style.Height(nd.h)).
					Role(ui.RoleButton).AccessSelected(selected).Label(text)
				if o.FocusID != "" && o.FocusID == item.ID {
					el.AutoFocus(ui.FocusOptions{PreventScroll: true})
				}
				dragged := false
				if o.Pan != nil {
					var prev ui.Point
					el.Style(style.Pressed(style.Cursor(style.CursorGrabbing))).OnPointer(func(ev ui.PointerEvent) {
						if ev.Button != 0 {
							return
						}
						if ev.Kind == ui.PointerPress {
							dragged = false
						}
						if ev.Kind == ui.PointerMove && prev != ev.Window {
							dragged = true
							o.Pan(ev.Window.X-prev.X, ev.Window.Y-prev.Y)
						}
						if (ev.Kind == ui.PointerRelease || ev.Kind == ui.PointerCancel) && dragged && o.PanEnd != nil {
							o.PanEnd()
						}
						prev = ev.Window
					})
				}
				color := textCol
				branchCol := branchInkFor(t, o, nd.branch)
				nodeRadius := roundRadiusForShape(shape, nd.h, i == n, i < n && item.Depth == 0, item.Panel)
				switch {
				case i == n:
					if item.Draw != nil {
						el.Style(style.Background(surfaceCol), style.BorderWidth(1), style.BorderColor(branchInkFor(t, o, 0).Alpha(.55)), style.Radius(min(float32(12), nodeRadius)))
					} else {
						el.Style(style.Background(rootFill), style.Radius(nodeRadius), style.Shadow(style.BoxShadow{Y: 2, Blur: 6, Color: branchInkFor(t, o, 0).Alpha(.18)}))
						color = rootText
					}
				case item.Image:
					el.Style(style.Background(bgCol.Alpha(0)))
				case item.CodeBlock:
					el.Style(style.Background(bgCol.Mix(textCol, .045).Mix(branchCol, .025)), style.BorderWidth(1), style.BorderColor(borderCol), style.Radius(nodeRadius))
				case item.Panel:
					el.Style(style.Background(bgCol.Alpha(0)), style.Radius(nodeRadius))
					el.Style(style.Hover(style.BorderWidth(1), style.BorderColor(borderCol.Alpha(.75))))
				case item.Depth == 0:
					rad := t.Space(1.5)
					if shape != ShapeDefault {
						rad = nodeRadius
					}
					el.Style(style.Background(branchCol.Alpha(.10)), style.BorderWidth(1), style.BorderColor(branchCol.Alpha(.30)), style.Radius(rad))
				case shape == ShapeRect || shape == ShapePill:
					el.Style(style.Background(surfaceCol.Mix(branchCol, .05)), style.BorderWidth(1), style.BorderColor(branchCol.Alpha(.22)), style.Radius(nodeRadius))
					el.Style(style.Hover(style.Background(surfaceCol.Mix(branchCol, .10))))
				default:
					el.Style(style.Background(bgCol.Alpha(0)), style.Radius(t.Space(1)))
					el.Style(style.Hover(style.Background(style.Palette.SurfaceHover)))
				}
				if o.Highlights != nil && o.Highlights[item.ID] {
					hlCol := style.RGB(0xF5, 0x9E, 0x0B)
					el.Style(style.Background(hlCol.Alpha(.18)), style.BorderWidth(1.5), style.BorderColor(hlCol.Alpha(.85)))
				}
				if selected {
					if item.CodeBlock {
						el.Style(style.BorderWidth(1.25), style.BorderColor(branchCol.Alpha(.65)))
					} else if item.Panel && !item.Image {
						el.Style(style.Background(branchCol.Alpha(.06)), style.BorderWidth(1.25), style.BorderColor(branchCol.Alpha(.50)))
					} else if i < n {
						el.Style(style.Background(branchCol.Alpha(.14)), style.BorderWidth(1.25), style.BorderColor(branchCol.Alpha(.52)))
					} else {
						el.Style(style.BorderWidth(1.5), style.BorderColor(branchInkFor(t, o, 0).Alpha(.75)))
					}
				}
				if o.Chosen != nil {
					el.OnClick(func() {
						if !dragged {
							o.Chosen(item.ID)
						}
						dragged = false
					})
				}
				if o.NodeMenu != nil {
					o.NodeMenu(el, item.ID)
				}
				if i < n && len(nd.kids) > 0 {
					el.OnShortcut(0, ui.KeySpace, func() {
						s.SetFolded(item.ID, !s.IsFolded(item.ID))
					})
				}
				if o.Navigate != nil || o.OnNodeKey != nil {
					el.OnKey(func(ev ui.KeyEvent) bool {
						if o.OnNodeKey != nil && o.OnNodeKey(item.ID, ev) {
							return true
						}
						if o.Navigate == nil || ev.Mods != 0 {
							return false
						}
						target := s.navigateFrom(rootItem, items, i, ev.Key, effLayout)
						if target != "" {
							o.Navigate(target)
							return true
						}
						return false
					})
				}
				if item.Draw != nil {
					el.Style(style.Overflow(style.Clip)).Draw(func(p *ui.Painter, r ui.Rect) {
						item.Draw(p, ui.Rect{X: r.X + (r.W-item.Width)/2, Y: r.Y + (r.H-item.Height)/2, W: item.Width, H: item.Height}, 1)
					})
				} else {
					el.Children(func() {
						label := ui.Text(text).Style(style.FontSize(fs), style.FontWeight(style.Weight(wt)), style.TextColor(color))
						if o.MaxWidth > 0 {
							label.Style(style.MaxWidth(o.MaxWidth))
						} else {
							label.Style(style.SingleLine(true))
						}
					})
				}
				if i < n && len(nd.kids) > 0 {
					count := 0
					if s.closed[item.ID] {
						count = nd.descendants
					}
					fold(s, item.ID, nd, ox, oy, !useUnderlineLeaf(shape, item), count, o)
				}
			}
			if i < n && s.closed[item.ID] {
				return
			}
			for _, j := range nd.kids {
				buildBranch(j)
			}
		}
		buildBranch(n)
	})
}

func (s *State) navigateFrom(rootItem Item, items []Item, i int, key ui.Key, layout LayoutKind) string {
	nodes := s.nodes
	n := len(items)
	nd := &nodes[i]
	unfoldAndFirst := func() string {
		if len(nd.kids) == 0 {
			return ""
		}
		if i < n && s.closed[items[i].ID] {
			delete(s.closed, items[i].ID)
			s.invalidate()
		}
		return items[nd.kids[0]].ID
	}
	parentID := func() string {
		if nd.parent == n {
			return rootItem.ID
		}
		if nd.parent >= 0 && nd.parent < n {
			return items[nd.parent].ID
		}
		return ""
	}

	switch layout {
	case LayoutOrgDown:
		switch key {
		case ui.KeyDown:
			return unfoldAndFirst()
		case ui.KeyUp:
			return parentID()
		case ui.KeyLeft:
			return navHorizontalTarget(nodes, items, i, -1)
		case ui.KeyRight:
			return navHorizontalTarget(nodes, items, i, 1)
		}
	case LayoutOrgUp:
		switch key {
		case ui.KeyUp:
			return unfoldAndFirst()
		case ui.KeyDown:
			return parentID()
		case ui.KeyLeft:
			return navHorizontalTarget(nodes, items, i, -1)
		case ui.KeyRight:
			return navHorizontalTarget(nodes, items, i, 1)
		}
	case LayoutTimeline:
		if i == n {
			if key == ui.KeyRight || key == ui.KeyDown || key == ui.KeyUp {
				return unfoldAndFirst()
			}
			return ""
		}
		switch key {
		case ui.KeyLeft:
			if hit := navHorizontalTarget(nodes, items, i, -1); hit != "" {
				return hit
			}
			if nd.timelineMain {
				return rootItem.ID
			}
		case ui.KeyRight:
			return navHorizontalTarget(nodes, items, i, 1)
		case ui.KeyUp:
			if nd.dir == dirUp {
				return unfoldAndFirst()
			}
			return parentID()
		case ui.KeyDown:
			if nd.dir == dirDown {
				return unfoldAndFirst()
			}
			return parentID()
		}
	default:
		switch key {
		case ui.KeyUp:
			return navVerticalTarget(nodes, items, i, -1)
		case ui.KeyDown:
			return navVerticalTarget(nodes, items, i, 1)
		case ui.KeyRight:
			if i == n {
				for _, j := range nd.kids {
					if !nodes[j].left {
						return items[j].ID
					}
				}
			} else if !nd.left {
				return unfoldAndFirst()
			} else {
				return parentID()
			}
		case ui.KeyLeft:
			if i == n {
				for _, j := range nd.kids {
					if nodes[j].left {
						return items[j].ID
					}
				}
			} else if nd.left {
				return unfoldAndFirst()
			} else {
				return parentID()
			}
		}
	}
	return ""
}

// stackKids places kids one under another, the middle of them all at y.
func stackKids(nodes []node, kids []int, x, y, gapY float32, left bool, branch int, place func(int, float32, float32, bool, int)) {
	var total float32
	for k, j := range kids {
		if k > 0 {
			total += gapY
		}
		total += nodes[j].tall
	}
	top := y - total/2
	for _, j := range kids {
		b := branch
		if b < 0 {
			b = nodes[j].branch
		}
		place(j, x, top+nodes[j].tall/2, left, b)
		top += nodes[j].tall + gapY
	}
}

// stackKidsHorizontal places kids side by side, centered horizontally at cx.
func stackKidsHorizontal(nodes []node, kids []int, cx, edgeY, gapX float32, up bool, branch int, place func(int, float32, float32, bool, int)) {
	var total float32
	for k, j := range kids {
		if k > 0 {
			total += gapX
		}
		total += nodes[j].wide
	}
	left := cx - total/2
	for _, j := range kids {
		b := branch
		if b < 0 {
			b = nodes[j].branch
		}
		place(j, left+nodes[j].wide/2, edgeY, up, b)
		left += nodes[j].wide + gapX
	}
}

// fold shows the dot at the outer end of item i that folds the count
// items under it, with the count while they are folded.
func fold(s *State, id string, nd node, ox, oy float32, centeredEdge bool, count int, o Options) {
	c := ui.Current()
	t := ui.Untrack(func() *ui.Theme { return c.Theme() })
	closed := s.closed[id]
	dotD := t.Space(2.25)
	pillW, pillH := dotD, dotD
	if closed {
		pillH = max(float32(15), t.Space(3.5))
		switch {
		case count >= 100:
			pillW = 26
		case count >= 10:
			pillW = 20
		default:
			pillW = pillH
		}
	}
	hitW := max(float32(18), pillW+4)
	hitH := max(float32(18), pillH+4)
	var cx, cy float32
	switch nd.dir {
	case dirDown:
		cx = ox + nd.x + nd.w/2
		cy = oy + nd.y + nd.h + t.Space(.5) + pillH/2
	case dirUp:
		cx = ox + nd.x + nd.w/2
		cy = oy + nd.y - t.Space(.5) - pillH/2
	case dirLeft:
		cx = ox + nd.x - t.Space(.5) - pillW/2
		cy = oy + nd.y + nd.h
		if centeredEdge {
			cy = oy + nd.y + nd.h/2
		}
	default:
		cx = ox + nd.x + nd.w + t.Space(.5) + pillW/2
		cy = oy + nd.y + nd.h
		if centeredEdge {
			cy = oy + nd.y + nd.h/2
		}
	}
	tip := o.FoldLabel
	if closed {
		tip = o.UnfoldLabel
	}
	b := ui.ButtonBase().Key("fold-"+id).Style(style.Position(style.Absolute), style.Left(cx-hitW/2), style.Top(cy-hitH/2), style.Justify(style.Center), style.Align(style.Center), style.Cursor(style.CursorPointer), style.Width(hitW), style.Height(hitH)).
		Label(tip).Tooltip(tip)
	b.OnClick(func() {
		s.SetFolded(id, !s.IsFolded(id))
	})
	color := branchInkFor(t, o, nd.branch)
	bg := effectiveBackground(t, o)
	if !closed {
		b.Draw(func(p *ui.Painter, r ui.Rect) {
			d := dotD
			if p.Hovered() {
				d += 2
			}
			dot := ui.Rect{X: r.X + (r.W-d)/2, Y: r.Y + (r.H-d)/2, W: d, H: d}
			p.Fill(dot, bg, d/2)
			p.Border(dot, color.Alpha(.75), 1.1, d/2)
		})
		return
	}
	b.Children(func() {
		ui.Box().Style(style.Width(pillW), style.Height(pillH), style.Radius(pillH/2), style.Align(style.Center), style.Justify(style.Center), style.Background(color)).Children(func() {
			ui.Text(fmt.Sprint(count)).Style(style.FontSize(max(9, t.FontSize-3.5)), style.FontWeight(style.Bold), style.TextColor(bg), style.NoWrap(true))
		})
	})
}

// Mix branch colors with the editor ink for legibility on either paper theme.
func branchInk(t *ui.Theme, colors []style.Color, k int) style.Color {
	base := t.Accent
	if len(colors) > 0 {
		base = colors[k%len(colors)]
	}
	return t.Text.MixOklab(base, .73)
}
