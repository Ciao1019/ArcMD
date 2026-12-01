package editor

import (
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/wiki"
)

func TestExtractMarkdownTextFastPathSemantics(t *testing.T) {
	src := "\xef\xbb\xbf---\nicon: \"📘\"\ntitle: 元数据标题\n---\n\n" +
		"# 一级标题 ###\n\n" +
		"包含 **粗体**、*斜体*、~~删除线~~、`行内代码`、[链接文字](https://example.com/path) 与 ![图注](assets/a.png)。\n\n" +
		"双链 [[目标笔记|显示名]]、嵌入 ![[其他#章节]] 与标签 #工作/2026 #Perf。\n\n" +
		"<!-- [[注释中忽略]] #IgnoredTag -->\n\n" +
		"> [!NOTE]\n> 提示正文内容\n\n" +
		"- [x] 完成任务\n" +
		"1. 有序条目\n\n" +
		"| 列一 | 列二 |\n| --- | :---: |\n| 单元格A | 单元格B |\n\n" +
		"<div align=\"center\">居中内容 <kbd>EnterKey</kbd></div>\n\n" +
		"<table><tr><td>左格</td><td>右格</td></tr></table>\n\n" +
		"```go\nfmt.Println(\"code_token\")\n```\n\n" +
		"含内联图片 ![](data:image/png;base64,AAAAABBBBBCCCCC) 尾段 &amp; 实体。\n"

	plain, icon := ExtractMarkdownText(src)
	if icon != "📘" {
		t.Fatalf("icon = %q, want 📘", icon)
	}
	for _, want := range []string{
		"一级标题",
		"粗体",
		"斜体",
		"删除线",
		"行内代码",
		"链接文字",
		"图注",
		"[[目标笔记|显示名]]",
		"![[其他#章节]]",
		"#工作/2026",
		"#Perf",
		"提示正文内容",
		"完成任务",
		"有序条目",
		"单元格A",
		"单元格B",
		"居中内容",
		"EnterKey",
		"左格 右格",
		`fmt.Println("code_token")`,
		"尾段 & 实体",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("ExtractMarkdownText missing %q in:\n%s", want, plain)
		}
	}
	for _, unwanted := range []string{
		"https://example.com/path",
		"assets/a.png",
		"注释中忽略",
		"IgnoredTag",
		"AAAAABBBBBCCCCC",
		"[!NOTE]",
		"<kbd>",
	} {
		if strings.Contains(plain, unwanted) {
			t.Fatalf("ExtractMarkdownText unexpectedly kept %q in:\n%s", unwanted, plain)
		}
	}
	links := wiki.Links(plain)
	if len(links) != 1 || links[0].Target != "目标笔记" {
		t.Fatalf("wiki.Links(plain) = %+v, want single 目标笔记", links)
	}
	tags := wiki.TagNames(plain)
	if len(tags) != 2 || tags[0] != "工作/2026" || tags[1] != "Perf" {
		t.Fatalf("wiki.TagNames(plain) = %+v", tags)
	}
}
