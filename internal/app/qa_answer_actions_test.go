package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/agent"
	"github.com/Ciao1019/ArcMD/internal/editor"
)

func TestQAAnswerCleanAndPlainText(t *testing.T) {
	raw := "## 泊松分布总结 [notes/prob.md#L10-L15]\n\n" +
		"> **重点**：公式 `$P(T=k)$` 与 [资料](https://example.com) 以及 [[双链笔记|显示名]]。<br/>下一行"

	cleaned := qaAnswerCleanMarkdown(raw)
	if strings.Contains(cleaned, "notes/prob.md#L10-L15") {
		t.Fatalf("expected citation markers stripped from clean markdown, got %q", cleaned)
	}
	if !strings.Contains(cleaned, "## 泊松分布总结") || !strings.Contains(cleaned, "`$P(T=k)$`") {
		t.Fatalf("clean markdown lost formatting: %q", cleaned)
	}

	plain := qaAnswerPlainText(raw)
	if strings.Contains(plain, "##") || strings.Contains(plain, "**") || strings.Contains(plain, "https://example.com") || strings.Contains(plain, "<br/>") {
		t.Fatalf("plain text retained markdown syntax: %q", plain)
	}
	if !strings.Contains(plain, "泊松分布总结") || !strings.Contains(plain, "显示名") || !strings.Contains(plain, "\n下一行") {
		t.Fatalf("plain text missing expected readable content: %q", plain)
	}
}

func TestQAAnswerInsertSaveAndCodeInsert(t *testing.T) {
	a, tt := newTestApp(t)
	spaceID := a.state.ActiveSpace().ID

	// Create and open an editable Markdown note.
	docPath := filepath.Join(root(a), "draft.md")
	if err := os.WriteFile(docPath, []byte("# 草稿\n\n原始段落\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open("draft.md")
	tt.Frame()

	answer := "## 复习要点 [draft.md#L3]\n\n1. 第一条\n2. 第二条"
	if !a.insertQAAnswerIntoCurrentDoc(answer) {
		t.Fatal("expected inserting answer into current doc to succeed")
	}
	md := editor.ExportMarkdown(a.doc.ed.Doc)
	if !strings.Contains(md, "复习要点") || strings.Contains(md, "draft.md#L3") {
		t.Fatalf("inserted doc content unexpected: %q", md)
	}

	// Single undo removes the inserted blocks cleanly.
	a.doc.ed.Engine.Undo()
	mdAfterUndo := editor.ExportMarkdown(a.doc.ed.Doc)
	if strings.Contains(mdAfterUndo, "复习要点") {
		t.Fatalf("expected single undo to revert inserted answer, got %q", mdAfterUndo)
	}

	// Insert fenced code block into current doc.
	if !a.insertQACodeIntoCurrentDoc("go", "fmt.Println(\"hi\")") {
		t.Fatal("expected inserting code block into current doc to succeed")
	}
	var foundCode bool
	for _, blk := range a.doc.ed.Doc.Blocks {
		if blk.Kind == "code" && blk.Language == "go" && strings.Contains(blk.Text(), "fmt.Println") {
			foundCode = true
			break
		}
	}
	if !foundCode {
		t.Fatalf("expected inserted go code block in document")
	}

	// Save answer as a new Markdown note.
	turn := &qaTurn{question: "总结一下概率论", answer: answer}
	rel, ok := a.saveQAAnswerAsNewDoc(spaceID, turn)
	if !ok || rel == "" {
		t.Fatal("expected saving answer as new doc to succeed")
	}
	if strings.Contains(rel, "draft.md") || strings.Contains(rel, "[") {
		t.Fatalf("saved note filename leaked citation tag: %q", rel)
	}
	data, err := os.ReadFile(filepath.Join(root(a), filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("reading saved note: %v", err)
	}
	if !strings.Contains(string(data), "## 复习要点") || strings.Contains(string(data), "draft.md#L3") {
		t.Fatalf("saved note content unexpected: %q", string(data))
	}

	// UI smoke test: finished turn renders action bar buttons and copies markdown.
	s := a.qaSession(spaceID)
	s.turns = []*qaTurn{turn}
	a.toggleQA()
	tt.Frame()
	tt.Advance(slide)
	tt.Frame()

	for _, label := range []string{"复制", "纯文本", "插入正文", "存为文档", "重新生成"} {
		if _, found := tt.Find(label); !found {
			t.Fatalf("expected action button %q in QA answer action bar", label)
		}
	}
}

func TestQAAnswerCleaningPreservesCodeBlocksAndInlineCode(t *testing.T) {
	raw := "说明正文 [notes/a.md#L5]，保留行内 `[notes/a.md#L5]`。\n\n" +
		"```python\n" +
		"# keep comment\n" +
		"def __init__(self):\n" +
		"    print(\"[notes/a.md#L5]\")\n" +
		"```\n"

	cleaned := qaAnswerCleanMarkdown(raw)
	if !strings.Contains(cleaned, "`[notes/a.md#L5]`") {
		t.Fatalf("inline code citation literal was stripped: %q", cleaned)
	}
	if !strings.Contains(cleaned, `print("[notes/a.md#L5]")`) {
		t.Fatalf("code block citation literal was stripped: %q", cleaned)
	}
	if strings.Contains(cleaned, "说明正文 [notes/a.md#L5]") {
		t.Fatalf("prose citation was not stripped: %q", cleaned)
	}

	plain := qaAnswerPlainText(raw)
	if !strings.Contains(plain, "# keep comment") || !strings.Contains(plain, "def __init__(self):") || !strings.Contains(plain, `print("[notes/a.md#L5]")`) {
		t.Fatalf("plain text corrupted fenced code content: %q", plain)
	}

	inlineRaw := "调用 `__init__` 和 `<br>` 保持原样，**粗体**正常去除。"
	inlinePlain := qaAnswerPlainText(inlineRaw)
	if !strings.Contains(inlinePlain, "__init__") || !strings.Contains(inlinePlain, "<br>") || strings.Contains(inlinePlain, "**") {
		t.Fatalf("plain text corrupted inline code spans: %q", inlinePlain)
	}
}

func TestQARegeneratePreservesOriginalAnswerOnFailure(t *testing.T) {
	a, _ := newTestApp(t)
	a.qa.sync = true
	spaceID := a.state.ActiveSpace().ID
	s := a.qaSession(spaceID)

	origTurn := &qaTurn{question: "什么是泊松分布", answer: "原有完整回答内容", start: 0}
	s.turns = []*qaTurn{origTurn}
	s.history = []agent.Message{
		{Role: agent.User, Text: "什么是泊松分布"},
		{Role: agent.Assistant, Text: "原有完整回答内容"},
	}

	// 1. Model not configured -> regenerate must keep original turn intact.
	a.regenerateQA(spaceID, origTurn)
	if len(s.turns) != 1 || s.turns[0] != origTurn || s.turns[0].answer != "原有完整回答内容" {
		t.Fatalf("unconfigured regenerate lost original answer: %+v", s.turns)
	}
	if len(s.history) != 2 {
		t.Fatalf("unconfigured regenerate corrupted history: %+v", s.history)
	}

	// 2. Provider fails -> regenerate must roll back to original turn & history.
	a.prefs.AI.Provider = "openai"
	a.prefs.AI.Model = "gpt-test"
	a.qa.key = "sk-test"
	a.qa.keyRead = true
	a.qa.provider = func(agent.Settings) agent.Provider {
		return failingQAProvider{err: errors.New("network timeout")}
	}
	a.regenerateQA(spaceID, origTurn)
	if len(s.turns) != 1 || s.turns[0] != origTurn || s.turns[0].answer != "原有完整回答内容" {
		t.Fatalf("failed regenerate did not roll back original answer: %+v", s.turns)
	}
	if len(s.history) != 2 || s.history[1].Text != "原有完整回答内容" {
		t.Fatalf("failed regenerate did not restore history: %+v", s.history)
	}
}

type failingQAProvider struct {
	err     error
	partial string
}

func (p failingQAProvider) Complete(_ context.Context, _ agent.Request, emit func(agent.Delta)) (agent.Response, error) {
	if p.partial != "" {
		emit(agent.Delta{Text: p.partial})
	}
	return agent.Response{}, p.err
}

func TestQARegenerateInterruptedStreamKeepsCompleteTurn(t *testing.T) {
	for _, failure := range []error{context.Canceled, errors.New("connection lost")} {
		a, _ := qaApp(t, &scripted{})
		id := a.state.ActiveSpace().ID
		s := a.qaSession(id)
		orig := &qaTurn{question: "Q", answer: "complete"}
		s.turns = []*qaTurn{orig}
		s.history = []agent.Message{{Role: agent.User, Text: "Q"}, {Role: agent.Assistant, Text: orig.answer}}
		a.qa.provider = func(agent.Settings) agent.Provider {
			return failingQAProvider{err: failure, partial: "unfinished"}
		}
		a.regenerateQA(id, orig)
		if len(s.turns) != 1 || s.turns[0] != orig || len(s.history) != 2 || s.history[1].Text != orig.answer {
			t.Errorf("interrupted regeneration (%v) replaced the complete answer: %+v", failure, s.history)
		}
	}
}

func TestQARetryAfterWriteKeepsActionCard(t *testing.T) {
	a, tt := qaApp(t, &scripted{steps: []func(agent.Request) agent.Message{reply("Done")}})
	s := a.qaSession(a.state.ActiveSpace().ID)
	original := &qaTurn{question: "Q", err: errors.New("connection lost"), actions: []*qaActionCard{{ID: "a1", Title: "Edit"}}}
	s.turns = []*qaTurn{original}
	s.history = []agent.Message{{Role: agent.User, Text: "Q"}, {Role: agent.Assistant, Text: "Failed"}}
	a.toggleQA()
	settle(tt)
	tt.Click("重试")
	tt.Frame()
	if len(s.turns) != 2 || s.turns[0] != original || len(original.actions) != 1 || s.turns[1].answer != "Done" {
		t.Fatalf("retry lost the write action or failed to start a new turn: %+v", s.turns)
	}
}

func TestQAQueuedSourceInsertionsKeepOrder(t *testing.T) {
	a, tt := newTestApp(t)
	if err := os.WriteFile(filepath.Join(root(a), "draft.md"), []byte("# Draft\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open("draft.md")
	tt.Frame()
	a.toggleSource()
	settle(tt)
	if !a.doc.sourceLiveTA || !a.insertQAAnswerIntoCurrentDoc("First") || !a.insertQACodeIntoCurrentDoc("go", "second()") {
		t.Fatal("expected two queued edits in a mounted source editor")
	}
	settle(tt)
	if !strings.Contains(a.doc.preview, "First\n\n```go\nsecond()\n```") || !strings.Contains(a.doc.preview, "# Draft") {
		t.Fatalf("source insertions lost or reordered: %q", a.doc.preview)
	}
}

func TestQASourceModeInsertAtSourceCaretPreservesMarkdown(t *testing.T) {
	a, tt := newTestApp(t)
	orig := "*keep asterisk bullet*\n\n第二段\n"
	if err := os.WriteFile(filepath.Join(root(a), "src.md"), []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open("src.md")
	tt.Frame()

	// Switch to Markdown source mode and place caret at end of document.
	a.doc.source = true
	a.doc.preview = orig
	a.doc.sourceInit = true
	a.doc.sourceSynced = orig
	a.doc.sourceCaret = len([]rune(orig))
	a.doc.sourceSelStart, a.doc.sourceSelEnd = a.doc.sourceCaret, a.doc.sourceCaret

	if !a.insertQAAnswerIntoCurrentDoc("新增结论 [src.md#L1]") {
		t.Fatal("expected source-mode answer insert to succeed")
	}
	if !strings.HasPrefix(a.doc.preview, "*keep asterisk bullet*") {
		t.Fatalf("source-mode insert rewrote original markdown syntax: %q", a.doc.preview)
	}
	if !strings.HasSuffix(strings.TrimSpace(a.doc.preview), "新增结论") {
		t.Fatalf("source-mode insert did not land at source caret: %q", a.doc.preview)
	}

	// Code insert in source mode also lands at current source caret.
	if !a.insertQACodeIntoCurrentDoc("go", "x := 1") {
		t.Fatal("expected source-mode code insert to succeed")
	}
	if !strings.Contains(a.doc.preview, "```go\nx := 1\n```") {
		t.Fatalf("source-mode code fence missing: %q", a.doc.preview)
	}
}

func TestQAAnswerActionBarHidesRegenerateOnOlderTurns(t *testing.T) {
	a, tt := newTestApp(t)
	spaceID := a.state.ActiveSpace().ID
	s := a.qaSession(spaceID)

	t1 := &qaTurn{question: "第一问", answer: "第一答"}
	s.turns = []*qaTurn{t1}
	a.toggleQA()
	tt.Frame()
	tt.Advance(slide)
	tt.Frame()

	// Append a second completed turn; only the latest turn should have Regenerate.
	t2 := &qaTurn{question: "第二问", answer: "第二答"}
	s.turns = []*qaTurn{t1, t2}
	a.modelChanged()
	tt.Frame()

	regenCount := 0
	for _, txt := range tt.Texts() {
		if txt == "重新生成" {
			regenCount++
		}
	}
	if regenCount != 1 {
		t.Fatalf("expected exactly 1 Regenerate button for 2 turns, got %d (texts=%q)", regenCount, tt.Texts())
	}
}

func TestQARegenerateSnapshotAndMutatingActionPreservation(t *testing.T) {
	a, _ := newTestApp(t)
	a.qa.sync = true
	spaceID := a.state.ActiveSpace().ID
	s := a.qaSession(spaceID)

	// 1. Mid-regenerate snapshot preserves previous successful turn and history.
	orig := &qaTurn{question: "Q1", answer: "原回答", start: 0}
	origHist := []agent.Message{
		{Role: agent.User, Text: "Q1"},
		{Role: agent.Assistant, Text: "原回答"},
	}
	inFlight := &qaTurn{
		question:    "Q1",
		start:       0,
		running:     true,
		prevTurn:    orig,
		prevHistory: origHist,
	}
	s.turns = []*qaTurn{inFlight}
	s.history = []agent.Message{{Role: agent.User, Text: "Q1"}}

	snap := a.snapshotQASession(spaceID, s)
	if len(snap.Turns) != 1 || snap.Turns[0].Answer != "原回答" || len(snap.History) != 2 {
		t.Fatalf("mid-regenerate snapshot lost original answer/history: %+v", snap)
	}
	inFlight.apply(agent.Event{Kind: agent.TextDelta, Text: "partial"})
	snap = a.snapshotQASession(spaceID, s)
	if len(snap.Turns) != 1 || snap.Turns[0].Answer != orig.answer || len(snap.History) != 2 || snap.History[1].Text != orig.answer {
		t.Fatalf("streaming snapshot overwrote the complete turn: %+v", snap)
	}

	// 2. Regenerating a turn that performed mutating actions keeps original turn & card.
	a.prefs.AI.Provider = "openai"
	a.prefs.AI.Model = "gpt-test"
	a.qa.key = "sk-test"
	a.qa.keyRead = true
	a.qa.provider = func(agent.Settings) agent.Provider {
		return failingQAProvider{err: errors.New("boom")}
	}
	actTurn := &qaTurn{
		question: "修改笔记",
		answer:   "已修改",
		actions:  []*qaActionCard{{ID: "a1", Title: "编辑笔记"}},
	}
	s.turns = []*qaTurn{actTurn}
	s.history = []agent.Message{{Role: agent.User, Text: "修改笔记"}, {Role: agent.Assistant, Text: "已修改"}}
	a.regenerateQA(spaceID, actTurn)
	if len(s.turns) != 2 || s.turns[0] != actTurn || len(s.turns[0].actions) != 1 {
		t.Fatalf("regenerating mutating turn must preserve original turn and action cards: %+v", s.turns)
	}
}

func TestQAAnswerSuggestedTitleReadOnlyReasonAndEmptyOlderErrorRow(t *testing.T) {
	// 1. Suggested title skips code block comments, non-ATX hashes, and strips citations/markup.
	codeFirst := &qaTurn{
		question: "怎么安装依赖",
		answer:   "```python\n# not a heading\npip install x\n```\n\n#tag 不是标题\n\n## **安装步骤** [notes/setup.md#L2]",
	}
	if got := qaAnswerSuggestedTitle(codeFirst); got != "安装步骤" {
		t.Fatalf("qaAnswerSuggestedTitle = %q, want %q", got, "安装步骤")
	}
	codeOnly := &qaTurn{
		question: "脚本怎么写",
		answer:   "```sh\n# shell comment\necho hi\n```",
	}
	if got := qaAnswerSuggestedTitle(codeOnly); got != "脚本怎么写" {
		t.Fatalf("code-only title fell into comment: %q", got)
	}

	// 2. Unclosed 4-backtick fence keeps inner 3-backtick line intact in plain text.
	nestedFence := "````md\n```go\nfmt.Println(1)\n```"
	if got := qaAnswerPlainText(nestedFence); !strings.HasSuffix(got, "```") {
		t.Fatalf("unclosed 4-backtick fence stripped inner triple-backtick line: %q", got)
	}

	// 3. Read-only doc reports the specific read-only reason.
	a, _ := newTestApp(t)
	if err := os.WriteFile(filepath.Join(root(a), "ro.md"), []byte("# RO\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.refreshTree()
	a.open("ro.md")
	a.doc.ed.ReadOnly = true
	if got := a.qaInsertDisabledReason(); got == "" || !strings.Contains(got, "只读") {
		t.Fatalf("expected read-only disabled reason, got %q", got)
	}

	// 4. Older empty failed turn must not emit an empty qaAnswerActionsRow.
	s := a.qaSession(a.state.ActiveSpace().ID)
	t1 := &qaTurn{question: "Q1", err: errors.New("timeout")}
	t2 := &qaTurn{question: "Q2", answer: "回答二"}
	s.turns = []*qaTurn{t1, t2}
	for _, r := range s.visibleRows() {
		if r.turn == t1 && r.kind == qaAnswerActionsRow {
			t.Fatalf("older empty failed turn emitted empty qaAnswerActionsRow: %+v", s.visibleRows())
		}
	}
}
