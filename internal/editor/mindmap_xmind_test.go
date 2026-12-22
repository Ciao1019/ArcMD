package editor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// mountMap shows only the map of a new editor, as the dock does while the
// writing surface is elsewhere.
func mountMap(t *testing.T, md string) (*Editor, *MindMap, *ui.Tester) {
	t.Helper()
	ed := New(md)
	m := &MindMap{}
	opts := Options{Theme: ui.LightTheme()}
	tt := ui.NewTester(func() {
		opts.Theme = ui.Current().Theme()
		m.View(ed, opts, 900, nil, false, func(bool) {}, "", nil)
	}, 900, 700)
	for range 4 {
		tt.Frame()
	}
	return ed, m, tt
}

func blockWithText(t *testing.T, ed *Editor, text string) string {
	t.Helper()
	for _, b := range ed.Doc.Blocks {
		if strings.Contains(b.Text(), text) {
			return b.ID
		}
	}
	t.Fatalf("no block with %q", text)
	return ""
}

const xmindSample = "# 项目计划\n\n## 设计阶段\n- 架构拆分\n  - 网关模块\n\n## 开发阶段\n- 网关压测\n- 灰度发布"

// Clicking a node keeps the focus in the map, so the map has to answer
// Cmd+Z and Shift+Cmd+Z itself, as typed, not through Editor.Undo.
func TestMapNodeUndoRedoKeys(t *testing.T) {
	ed, _, tt := mountMap(t, xmindSample)
	if err := tt.Click("灰度发布"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyDelete)
	if strings.Contains(ExportMarkdown(ed.Doc), "灰度发布") {
		t.Fatal("Delete did not remove the branch")
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if !strings.Contains(ExportMarkdown(ed.Doc), "灰度发布") {
		t.Fatal("Cmd+Z with a map node focused did not undo the delete")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if strings.Contains(ExportMarkdown(ed.Doc), "灰度发布") {
		t.Fatal("Shift+Cmd+Z with the map focused did not redo the delete")
	}
	tt.Key(ui.Cmd, ui.KeyZ)

	// The search field keeps Cmd+Z for its own text.
	if err := tt.Click("查找节点"); err != nil {
		t.Fatal(err)
	}
	tt.Type("网关")
	rev := ed.Revision()
	tt.Key(ui.Cmd, ui.KeyZ)
	if ed.Revision() != rev {
		t.Fatal("Cmd+Z in the node search field undid a document edit")
	}
}

// After a delete the focus moves to the next node, so key repeat must not
// go on deleting.
func TestMapNodeDeleteIgnoresKeyRepeat(t *testing.T) {
	ed, m, tt := mountMap(t, xmindSample)
	id := blockWithText(t, ed, "网关压测")
	if err := tt.Click("网关压测"); err != nil {
		t.Fatal(err)
	}
	before := len(ed.Doc.Blocks)
	for _, key := range []ui.Key{ui.KeyDelete, ui.KeyBackspace} {
		if !m.handleNodeKey(ed, id, ui.KeyEvent{Key: key, Repeat: true}) {
			t.Fatalf("repeated %v was passed on", key)
		}
	}
	if len(ed.Doc.Blocks) != before {
		t.Fatalf("held Delete removed branches: %d blocks, want %d", len(ed.Doc.Blocks), before)
	}
	tt.Key(0, ui.KeyDelete)
	if len(ed.Doc.Blocks) != before-1 {
		t.Fatalf("a single Delete left %d blocks, want %d", len(ed.Doc.Blocks), before-1)
	}
}

// Document.Validate accepts indents up to 12, so a child of a node at 12
// cannot be added; saving would fail otherwise.
func TestMapAddChildStopsAtMaxIndent(t *testing.T) {
	for _, kind := range []string{"bullet", "paragraph"} {
		t.Run(kind, func(t *testing.T) {
			ed, m, tt := mountMap(t, "# 根\n\n深层节点")
			var notes []string
			m.SetActions(MapActions{Notify: func(s string) { notes = append(notes, s) }})
			id := blockWithText(t, ed, "深层节点")
			ed.Engine.Edit(func() {
				b := ed.blockByID(id)
				b.Kind, b.Indent = kind, mapMaxIndent
			})
			ed.sync()
			tt.Frame()
			tt.Frame()
			if err := tt.Click("深层节点"); err != nil {
				t.Fatal(err)
			}
			before := len(ed.Doc.Blocks)
			tt.Key(0, ui.KeyTab)
			if m.addChildNode(ed, id, "todo") {
				t.Fatal("added a sub-task past the maximum indent")
			}
			if len(ed.Doc.Blocks) != before {
				t.Fatalf("Tab at the maximum indent added a node: %d blocks, want %d", len(ed.Doc.Blocks), before)
			}
			if err := ed.Doc.Validate(); err != nil {
				t.Fatalf("document no longer saves: %v", err)
			}
			if len(notes) == 0 {
				t.Fatal("no notice said why the node was not added")
			}
		})
	}
}

// A node reached with Tab passes Tab on; only a node picked with a click or
// the arrow keys adds a child with it.
func TestMapTabOnlyAddsOnPickedNode(t *testing.T) {
	ed, _, tt := mountMap(t, xmindSample)
	before := len(ed.Doc.Blocks)
	if err := tt.Focus("设计阶段"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyTab)
	if len(ed.Doc.Blocks) != before {
		t.Fatal("Tab on a node reached by focus traversal added a child")
	}
	if tt.Focused("设计阶段") {
		t.Fatal("Tab did not move the focus on")
	}

	// An arrow key picks the node it lands on.
	if err := tt.Focus("设计阶段"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if !tt.Focused("架构拆分") {
		t.Fatal("Right did not move to the first child")
	}
	tt.Key(0, ui.KeyTab)
	if len(ed.Doc.Blocks) != before+1 {
		t.Fatalf("Tab after an arrow key: %d blocks, want %d", len(ed.Doc.Blocks), before+1)
	}
	tt.Key(ui.Cmd, ui.KeyZ)

	// A click picks the node until it loses the focus.
	if err := tt.Click("开发阶段"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Focus("设计阶段"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Focus("开发阶段"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyTab)
	if len(ed.Doc.Blocks) != before {
		t.Fatal("Tab added a child on a node the focus had left and come back to")
	}
	if err := tt.Click("开发阶段"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyTab)
	if len(ed.Doc.Blocks) != before+1 {
		t.Fatalf("Tab after a click: %d blocks, want %d", len(ed.Doc.Blocks), before+1)
	}
}

// Siblings in the map need not be siblings in the document; a move that
// would change a node's level is refused.
func TestMapMoveBranchKeepsLevels(t *testing.T) {
	cases := []struct {
		name, md, node string
		dir            int
	}{
		{"intro paragraph past a heading", "# Root\n\nIntro paragraph\n\n## A\n\nText under A", "Intro paragraph", 1},
		{"heading past a shallower sibling", "# Root\n\n### Deep\n\n## B\n\n### Under B", "Deep", 1},
		{"heading before a deeper sibling", "# Root\n\n### Deep\n\n## B\n\n### Under B", "B", -1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ed, m, tt := mountMap(t, c.md)
			if err := tt.Click(c.node); err != nil {
				t.Fatal(err)
			}
			id := blockWithText(t, ed, c.node)
			if m.canMoveBranch(ed, id, c.dir) {
				t.Fatal("the context menu would offer the move")
			}
			before := ExportMarkdown(ed.Doc)
			key := ui.KeyDown
			if c.dir < 0 {
				key = ui.KeyUp
			}
			tt.Key(ui.Alt, key)
			if got := ExportMarkdown(ed.Doc); got != before {
				t.Fatalf("Alt+arrow changed a level:\n%s", got)
			}
		})
	}

	// Real siblings still move.
	ed, _, tt := mountMap(t, xmindSample)
	if err := tt.Click("网关压测"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Alt, ui.KeyDown)
	md := ExportMarkdown(ed.Doc)
	if strings.Index(md, "灰度发布") > strings.Index(md, "网关压测") {
		t.Fatalf("Alt+Down did not swap list siblings:\n%s", md)
	}
}

// With a branch focused, Enter on its root adds a child the view shows.
func TestMapEnterOnFocusedBranchRootAddsChild(t *testing.T) {
	ed, m, tt := mountMap(t, xmindSample)
	root := blockWithText(t, ed, "设计阶段")
	m.setFocusRoot(root)
	m.refresh()
	tt.Frame()
	tt.Frame()
	if err := tt.Click("设计阶段"); err != nil {
		t.Fatal(err)
	}
	before := len(ed.Doc.Blocks)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(ed.Doc.Blocks) != before+1 {
		t.Fatalf("Enter on the focused root: %d blocks, want %d", len(ed.Doc.Blocks), before+1)
	}
	added := ed.Engine.LeafAt(ed.Caret).Owner
	viewRoot, items, _ := m.viewTree()
	if viewRoot.ID != root {
		t.Fatalf("the branch lost its focus: view root %q", viewRoot.ID)
	}
	found := false
	for _, it := range items {
		found = found || it.ID == added
	}
	if !found {
		t.Fatal("the new node is outside the focused branch")
	}
}

// Node search reads whole blocks, not the excerpt a node shows.
func TestMapSearchMatchesFullBlockText(t *testing.T) {
	long := strings.Repeat("前文内容很长", 16) + " gateway " + strings.Repeat("后文", 40)
	md := "# 根\n\n" + long + "\n\n- " + strings.Repeat("列表", 50) + "末尾关键词\n\n| 列一 | 列二 |\n| --- | --- |\n| a | 表格深处 |"
	ed, m, tt := mountMap(t, md)
	for _, it := range m.items {
		if strings.Contains(it.Text, "gateway") || strings.Contains(it.Text, "末尾关键词") {
			t.Fatalf("the excerpt already holds the query; the test proves nothing: %q", it.Text)
		}
	}
	if err := tt.Click("查找节点"); err != nil {
		t.Fatal(err)
	}
	for _, q := range []struct{ query, block string }{
		{"GATEWAY", "gateway"},
		{"末尾关键词", "末尾关键词"},
		{"表格深处", "表格深处"},
	} {
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type(q.query)
		tt.Frame()
		want := ""
		for _, b := range ed.Doc.Blocks {
			if strings.Contains(blockPlainText(b), q.block) {
				want = b.ID
			}
		}
		if len(m.searchMatches) != 1 || m.searchMatches[0] != want {
			t.Fatalf("search %q matched %v; want [%s]", q.query, m.searchMatches, want)
		}
	}
}

// The fold button follows the tree: it is there when a small map opens,
// and it changes when a node's own toggle folds a branch.
func TestMapFoldButtonFollowsTree(t *testing.T) {
	_, m, tt := mountMap(t, xmindSample)
	if _, ok := tt.Find("折叠分支"); !ok {
		t.Fatal("no Collapse Branches button when the map opened")
	}
	if err := tt.Click("设计阶段"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if !m.tree.HasFolded() {
		t.Fatal("Space did not fold the branch")
	}
	if _, ok := tt.Find("全部展开"); !ok {
		t.Fatal("the fold button did not change to Expand All after a node folded")
	}
}
