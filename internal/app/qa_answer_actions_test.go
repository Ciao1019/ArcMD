package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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
