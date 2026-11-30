package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestNoteSectionSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render note sections")
	for _, name := range []string{"note-section-light", "note-section-dark"} {
		t.Run(name, func(t *testing.T) {
			a, tester := newTestApp(t)
			if name == "note-section-dark" {
				tester.SetDark(true)
			}
			writeElsewhere(t, a, "系统设计.md", "# 系统设计\n\n## 架构\n\n文档使用 **结构化块模型**，由原生编辑器负责排版与交互。\n\n### 数据流\n\n- 读取源文档的当前内容\n- 按标题范围渲染只读章节\n\n## 后续规划\n\n这段不应出现在引用中。")
			writeElsewhere(t, a, "项目笔记.md", "# 项目笔记\n\n引用设计文档中的架构章节：\n\n![[系统设计#架构]]\n\n这里继续编辑当前笔记。\n\n![[系统设计#不存在的标题]]")
			a.refreshTree()
			a.open("项目笔记.md")
			for range 4 {
				tester.Frame()
				tester.Advance(200 * time.Millisecond)
			}
			savePNG(t, filepath.Join(dir, name+".png"), tester)
		})
	}
}

func TestNoteSectionCompletionSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT to render note section completion")
	for _, name := range []string{"note-section-completion-light", "note-section-completion-dark"} {
		t.Run(name, func(t *testing.T) {
			a, tester := newTestApp(t)
			if name == "note-section-completion-dark" {
				tester.SetDark(true)
			}
			writeElsewhere(t, a, "日记模板.md", "# 日记模板\n\n## 这是2级标题\n\n正文\n\n##### 这是5级标题\n\n五级正文")
			writeElsewhere(t, a, "宿主.md", "")
			a.refreshTree()
			a.open("宿主.md")
			a.doc.ed.RequestFocus = true
			tester.Frame()
			tester.Type("!")
			tester.Type("[")
			tester.Type("[")
			tester.Frame()
			tester.Type("日记模板")
			tester.Frame()
			tester.Key(0, ui.KeyEnter)
			tester.Frame()
			tester.Type("#")
			tester.Frame()
			for range 3 {
				tester.Frame()
				tester.Advance(100 * time.Millisecond)
			}
			savePNG(t, filepath.Join(dir, name+".png"), tester)
		})
	}
}
