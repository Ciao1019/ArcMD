package editor

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/pdf"
	"github.com/egoist/mygo/ui"
)

func TestAbsoluteImagePathImportAndExport(t *testing.T) {
	t.Run("posix-chinese-hyphen-spaces-and-percent", func(t *testing.T) {
		md := strings.Join([]string{
			`![架构图](/Users/alice/图片/测试-图片.png)`,
			``,
			`![裸空格](/Users/alice/我的图片/测试 - 图片.png)`,
			``,
			`![带括号](/Users/alice/我的图片/测试 (1) - 图片.png)`,
			``,
			`![尖括号](</Users/alice/我的图片/尖括号 - 图片.png>)`,
			``,
			`![带标题](/Users/alice/我的图片/测试 - 图片.png "示例标题")`,
			``,
			`![百分号](/Users/alice/50%-中文.png)`,
			``,
			`![百分号空格](/Users/alice/50% - 中文.png)`,
			``,
			`![井号文件名](/Users/alice/C#-中文-图片.png)`,
			``,
			`![编码路径](/Users/alice/%E4%B8%AD%E6%96%87-%E5%9B%BE%E7%89%87.png)`,
			``,
			`行内 ![图标A](/Users/alice/图片/中文 - 图标.png) 与 <img src="/Users/alice/图片/徽章-1.svg" alt="徽章" width="80"> 和公式 $x=1$ 还有 [![链接图](/Users/alice/图片/链接 - 图.png)](https://example.com)。`,
			``,
			`![[/Users/alice/图片/黑曜石-图片.png|360]]`,
			``,
			`![[/Users/alice/图片/黑曜石 - 空格.png]]`,
		}, "\n") + "\n"

		doc := ImportMarkdown(md)
		if err := doc.Validate(); err != nil {
			t.Fatalf("Validate failed: %v", err)
		}

		wantBlocks := []struct {
			kind  string
			url   string
			alt   string
			width float32
		}{
			{"image", "/Users/alice/图片/测试-图片.png", "架构图", 0},
			{"image", "/Users/alice/我的图片/测试 - 图片.png", "裸空格", 0},
			{"image", "/Users/alice/我的图片/测试 (1) - 图片.png", "带括号", 0},
			{"image", "/Users/alice/我的图片/尖括号 - 图片.png", "尖括号", 0},
			{"image", "/Users/alice/我的图片/测试 - 图片.png", "带标题", 0},
			{"image", "/Users/alice/50%-中文.png", "百分号", 0},
			{"image", "/Users/alice/50% - 中文.png", "百分号空格", 0},
			{"image", "/Users/alice/C#-中文-图片.png", "井号文件名", 0},
			{"image", "/Users/alice/%E4%B8%AD%E6%96%87-%E5%9B%BE%E7%89%87.png", "编码路径", 0},
			{"paragraph", "", "", 0},
			{"image", "/Users/alice/图片/黑曜石-图片.png", "", 360},
			{"image", "/Users/alice/图片/黑曜石 - 空格.png", "", 0},
		}
		if len(doc.Blocks) != len(wantBlocks) {
			t.Fatalf("got %d blocks, want %d: %+v", len(doc.Blocks), len(wantBlocks), doc.Blocks)
		}
		for i, want := range wantBlocks {
			b := doc.Blocks[i]
			if b.Kind != want.kind || b.URL != want.url || b.ImageWidth != want.width {
				t.Fatalf("block %d = {Kind:%q URL:%q Width:%v}, want %+v", i, b.Kind, b.URL, b.ImageWidth, want)
			}
			if want.kind == "image" && b.Text() != want.alt {
				t.Fatalf("block %d alt = %q, want %q", i, b.Text(), want.alt)
			}
		}

		// Verify inline images + math + linked inline image in paragraph block 9.
		var inlineURLs []string
		var linkedURL string
		for _, r := range doc.Blocks[9].Runs {
			if r.IsImage() {
				inlineURLs = append(inlineURLs, r.Image.URL)
				if r.Style.Link != "" {
					linkedURL = r.Style.Link
				}
			}
		}
		wantInline := []string{
			"/Users/alice/图片/中文 - 图标.png",
			"/Users/alice/图片/徽章-1.svg",
			"/Users/alice/图片/链接 - 图.png",
		}
		if len(inlineURLs) != len(wantInline) {
			t.Fatalf("inline image URLs = %q, want %q (runs=%+v)", inlineURLs, wantInline, doc.Blocks[9].Runs)
		}
		for i := range wantInline {
			if inlineURLs[i] != wantInline[i] {
				t.Fatalf("inline[%d] = %q, want %q", i, inlineURLs[i], wantInline[i])
			}
		}
		if linkedURL != "https://example.com" {
			t.Fatalf("linked inline image href = %q, want https://example.com", linkedURL)
		}

		// Unedited round-trip preserves exact ImportSource.
		if got := ExportMarkdown(doc); got != md {
			t.Fatalf("unedited round-trip mismatch:\ngot:\n%s\nwant:\n%s", got, md)
		}

		// Edited export wraps space-containing destinations in <...> for valid CommonMark.
		edited := doc.Clone()
		edited.ImportSource = ""
		exported := ExportMarkdown(edited)
		for _, want := range []string{
			`![架构图](/Users/alice/图片/测试-图片.png)`,
			`![裸空格](</Users/alice/我的图片/测试 - 图片.png>)`,
			`![带括号](</Users/alice/我的图片/测试 (1) - 图片.png>)`,
			`![百分号](/Users/alice/50%-中文.png)`,
			`![百分号空格](</Users/alice/50% - 中文.png>)`,
			`<img src="/Users/alice/图片/徽章-1.svg" alt="徽章" width="80">`,
			`[![链接图](</Users/alice/图片/链接 - 图.png>)](https://example.com)`,
		} {
			if !strings.Contains(exported, want) {
				t.Fatalf("edited ExportMarkdown missing %q:\n%s", want, exported)
			}
		}
	})

	t.Run("local-file-uri-and-windows-paths", func(t *testing.T) {
		md := strings.Join([]string{
			`![本地协议](file:///Users/alice/图片/中文-图片.png)`,
			``,
			`![本地空格](file:///Users/alice/图片/中文 - 图片.png)`,
			``,
			`<img src="file:///Users/alice/图片/中文-图片.png" alt="HTML本地" width="240">`,
			``,
			`![Win正斜杠](C:/Users/alice/图片/中文-图片.png)`,
			``,
			`![Win反斜杠](C:\Users\alice\图片\中文-图片.png)`,
			``,
			`![Win前导横杠](C:\Users\alice\-图片.png)`,
			``,
			`![Win空格](C:\Users\alice\图片\中文 - 图片.png)`,
			``,
			`![Win尖括号](<C:\Users\alice\.assets\-图片.png>)`,
			``,
			`<img src="C:\Users\alice\图片\中文-图片.png" alt="WinHTML" width="180">`,
			``,
			`![[C:\Users\alice\图片\黑曜石-图片.png]]`,
			``,
			`行内 <img src="file:///Users/alice/图片/小图-1.png" width="20"> 和 ![win](C:\Users\alice\-小图.png)。`,
		}, "\n") + "\n"

		doc := ImportMarkdown(md)
		if err := doc.Validate(); err != nil {
			t.Fatalf("Validate failed: %v", err)
		}

		wantURLs := []string{
			"file:///Users/alice/图片/中文-图片.png",
			"file:///Users/alice/图片/中文 - 图片.png",
			"file:///Users/alice/图片/中文-图片.png",
			"C:/Users/alice/图片/中文-图片.png",
			`C:\Users\alice\图片\中文-图片.png`,
			`C:\Users\alice\-图片.png`,
			`C:\Users\alice\图片\中文 - 图片.png`,
			`C:\Users\alice\.assets\-图片.png`,
			`C:\Users\alice\图片\中文-图片.png`,
			`C:\Users\alice\图片\黑曜石-图片.png`,
		}
		if len(doc.Blocks) != len(wantURLs)+1 {
			t.Fatalf("got %d blocks, want %d: %+v", len(doc.Blocks), len(wantURLs)+1, doc.Blocks)
		}
		for i, want := range wantURLs {
			b := doc.Blocks[i]
			if b.Kind != "image" || b.URL != want {
				t.Fatalf("block %d = {Kind:%q URL:%q}, want image %q", i, b.Kind, b.URL, want)
			}
		}

		var inlineURLs []string
		for _, r := range doc.Blocks[len(wantURLs)].Runs {
			if r.IsImage() {
				inlineURLs = append(inlineURLs, r.Image.URL)
			}
		}
		if len(inlineURLs) != 2 || inlineURLs[0] != "file:///Users/alice/图片/小图-1.png" || inlineURLs[1] != `C:\Users\alice\-小图.png` {
			t.Fatalf("unexpected inline URLs: %q", inlineURLs)
		}

		if got := imageName(`C:\Users\alice\图片\中文-图片.png`); got != "中文-图片.png" {
			t.Fatalf("imageName(Windows) = %q, want 中文-图片.png", got)
		}

		// Markdown export preserves local file:/// and Windows image URLs cleanly.
		edited := doc.Clone()
		edited.ImportSource = ""
		mdOut := ExportMarkdown(edited)
		for _, want := range []string{
			`file:///Users/alice/图片/中文-图片.png`,
			`<file:///Users/alice/图片/中文 - 图片.png>`,
			`C:\Users\alice\-图片.png`,
			`<C:\Users\alice\图片\中文 - 图片.png>`,
			`<img src="file:///Users/alice/图片/小图-1.png" alt="" width="20">`,
		} {
			if !strings.Contains(mdOut, want) {
				t.Fatalf("ExportMarkdown missing %q:\n%s", want, mdOut)
			}
		}
		// Re-importing exported Markdown preserves Windows backslash paths without stripping \-.
		reimported := ImportMarkdown(mdOut)
		if reimported.Blocks[5].Kind != "image" || reimported.Blocks[5].URL != `C:\Users\alice\-图片.png` {
			t.Fatalf("reimport mangled Windows backslash path: %+v", reimported.Blocks[5])
		}

		// ExportHTML and ExportHTMLPage MUST NOT leak file:// or Windows C:\ image URLs.
		htmlOut := ExportHTML(edited)
		if strings.Contains(htmlOut, "file://") || strings.Contains(htmlOut, `C:\`) || strings.Contains(htmlOut, `C:/`) {
			t.Fatalf("ExportHTML leaked file:// or Windows drive path:\n%s", htmlOut)
		}

		// Vector PDF export MUST NOT emit file:// /URI annotations.
		pdfEd := New("")
		pdfEd.Engine = document.NewEngine(edited)
		pdfEd.sync()
		opts := Options{Width: 794, Theme: ui.LightTheme()}
		pdfEd.layout(opts)
		var pdfBuf bytes.Buffer
		pw := pdf.NewWriter(&pdfBuf, "abs-image-safety")
		vp := pw.NewVectorPage(595, 842)
		pdfEd.ExportVectorPage(vp, opts, 0, 1000, 0, 1, []float32{0}, 794, 1123, 48)
		if err := pw.FinishVectorPage(vp); err != nil {
			t.Fatal(err)
		}
		if err := pw.Close(); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(pdfBuf.String(), "file://") {
			t.Fatal("PDF export leaked file:// URI")
		}
	})

	t.Run("security-and-anti-false-positive", func(t *testing.T) {
		md := strings.Join([]string{
			"`![code](/Users/alice/中文 - 图.png)`",
			``,
			`![note](this is prose not an image)`,
			``,
			`![passwd](file:///etc/passwd)`,
			``,
			`<img src="file:///etc/passwd" width="40">`,
			``,
			`![remote-file](file://evil.host/中文-图片.png)`,
			``,
			`<img src="file://evil.host/中文-图片.png" width="40">`,
			``,
			`![unc](\\server\share\中文-图片.png)`,
			``,
			`<img src="\\server\share\中文-图片.png" width="40">`,
			``,
			`![ads](C:\Users\alice\中文-图片.png:secret)`,
			``,
			`![[//server/share/中文-图片.png]]`,
			``,
			`![[/etc/passwd]]`,
			``,
			`[local-link](file:///Users/alice/图片/中文-图片.png)`,
		}, "\n") + "\n"

		doc := ImportMarkdown(md)
		for i, b := range doc.Blocks {
			if b.Kind == "image" {
				t.Fatalf("block %d unexpectedly imported as image: %+v", i, b)
			}
			for _, r := range b.Runs {
				if r.IsImage() {
					t.Fatalf("block %d unexpectedly imported inline image: %+v", i, r)
				}
				if r.Style.Link != "" {
					t.Fatalf("block %d unexpectedly imported dangerous link: %q", i, r.Style.Link)
				}
			}
		}
	})
}
