package editor

import (
	"strings"
	"testing"
)

func TestImportHTML(t *testing.T) {
	doc := ImportHTML(`<meta charset="utf-8"><style>p{}</style>
<h1>Title</h1>
<p>Some <b>bold</b>, <span style="font-style: italic">italic</span>, <kbd>Ctrl</kbd>, <q>quoted</q> and <a href="https://go.dev">a link</a>.<br>Second line</p>
<ul><li>one<ul><li>nested</li></ul></li><li><input type="checkbox" checked> done</li></ul>
<ol><li>first</li></ol>
<blockquote><p>quoted</p></blockquote>
<pre><code class="language-go">fmt.Println("hi")
</code></pre>
<hr>
<table><tr><th>a</th><th>b</th></tr><tr><td><i>c</i></td></tr></table>
<img src="https://x/y.png" alt="pic"><script>alert(1)</script>`)
	var got []string
	for _, b := range doc.Blocks {
		got = append(got, b.Kind+":"+b.Text())
	}
	want := []string{
		"heading:Title", "paragraph:Some bold, italic, Ctrl, “quoted” and a link.", "paragraph:Second line",
		"bullet:one", "bullet:nested", "task:done", "numbered:first", "quote:quoted",
		`code:fmt.Println("hi")`, "rule:", "table:", "image:pic",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("blocks\n got %q\nwant %q", got, want)
	}
	b := doc.Blocks
	if b[0].Level != 1 || b[4].Indent != 1 || !b[5].Checked || b[8].Language != "go" || b[11].URL != "https://x/y.png" {
		t.Errorf("attributes: level %d indent %d checked %v lang %q img %q", b[0].Level, b[4].Indent, b[5].Checked, b[8].Language, b[11].URL)
	}
	runs := b[1].Runs
	if !runs[1].Style.Bold || !runs[3].Style.Italic || !runs[5].Style.Kbd || runs[5].Style.Code || runs[7].Style.Link != "https://go.dev" {
		t.Errorf("styles %+v", runs)
	}
	table := b[10]
	if len(table.Children) != 2 || len(table.Children[1].Children) != 2 || !table.Children[1].Children[0].Runs[0].Style.Italic {
		t.Errorf("table %+v", table.Children)
	}
	if err := doc.Validate(); err != nil {
		t.Fatal(err)
	}
	if rich(ImportHTML("<p>just text</p>")) {
		t.Error("plain text counted as rich")
	}
}

func TestImportHTMLDocumentReaderFeatures(t *testing.T) {
	src := `<html><head><title>Reader Title</title></head><body>
<h1 id="TopAnchor">Heading</h1>
<p hidden>Hidden paragraph</p>
<div style="display: none"><p>Also hidden</p></div>
<figure>
  <img src="../Images/photo.png" alt="Diagram">
  <figcaption>Figure 1 caption</figcaption>
</figure>
<svg viewBox="0 0 100 100"><image xlink:href="cover.jpg"/></svg>
<img src="pixel.gif" width="1" height="1">
<dl><dt>Term</dt><dd>Definition</dd></dl>
<a id="sec-table"></a>
<table><caption>Perf Table</caption><tr><th>K</th><th>V</th></tr><tr><td>A</td><td>1</td></tr></table>
<details><summary>Details</summary><p>Expanded body</p></details>
</body></html>`
	res := ImportHTMLDocument(src, HTMLImportOptions{
		EmbedImages: true,
		ResolveSrc: func(s string) string {
			if s == "../Images/photo.png" {
				return "epub:Images/photo.png"
			}
			return s
		},
	})
	if res.Title != "Reader Title" {
		t.Fatalf("Title = %q", res.Title)
	}
	if res.Anchors["TopAnchor"] == "" || res.Anchors["topanchor"] == "" || res.Anchors["sec-table"] == "" {
		t.Fatalf("missing anchor mappings: %+v", res.Anchors)
	}
	var got []string
	var imgURLs []string
	for _, b := range res.Doc.Blocks {
		got = append(got, b.Kind+":"+b.Text())
		if b.Kind == "image" {
			imgURLs = append(imgURLs, b.URL)
		}
	}
	joined := strings.Join(got, "|")
	if strings.Contains(joined, "Hidden paragraph") || strings.Contains(joined, "Also hidden") {
		t.Fatalf("hidden element leaked into blocks: %s", joined)
	}
	if len(imgURLs) != 2 || imgURLs[0] != "epub:Images/photo.png" || imgURLs[1] != "cover.jpg" {
		t.Fatalf("unexpected embedded image URLs: %+v (blocks=%s)", imgURLs, joined)
	}
	if !strings.Contains(joined, "Figure 1 caption") || !strings.Contains(joined, "Perf Table") || !strings.Contains(joined, "Expanded body") {
		t.Fatalf("missing reader blocks: %s", joined)
	}
	if err := res.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestImportHTMLRemoteImages(t *testing.T) {
	uuidURL := "https://cdn.example.com/2335/f4cfba3e-48e8-496b-98c2-a036b424d923"
	src := `<ol start="3"><li>第三条<br>续行<br><span><img src="` + uuidURL + `" alt="image.png"></span></li></ol>
<p><a href="` + uuidURL + `"><img src="` + uuidURL + `" alt="self-linked"></a></p>
<p><img src="data:image/svg+xml,%3Csvg/%3E" data-src="https://cdn.example.com/lazy.webp" alt="lazy"></p>
<picture><source srcset="https://cdn.example.com/hero.png"><img alt="hero"></picture>
<p>前缀 <img src="https://cdn.example.com/icon.png" alt="ico" width="20" height="18"> 后缀</p>
<p><a href="https://example.com/ci"><img src="https://cdn.example.com/badge.svg" alt="CI"></a> <img src="https://cdn.example.com/b2.svg" alt="B2"></p>
<table><tr><td><img src="https://cdn.example.com/cell.png" alt="cell"></td></tr></table>
<p><img src="https://cdn.example.com/pixel.gif" width="1" height="1" alt="track">keep</p>
<p><img src="file:///Users/alice/secret.png" alt="local-only"><img src="/static/rel.png" alt="rel-only"><img src="javascript:alert(1)" alt="xss"></p>
<pre><code>line<img src="https://cdn.example.com/in-pre.png" alt="ignored"></code></pre>`

	doc := ImportHTML(src)
	if err := doc.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}

	// Standalone images (extensionless UUID, self-linked, data-src lazy, <picture>) become image blocks.
	wantStandalone := []struct {
		url string
		alt string
	}{
		{uuidURL, "image.png"},
		{uuidURL, "self-linked"},
		{"https://cdn.example.com/lazy.webp", "lazy"},
		{"https://cdn.example.com/hero.png", "hero"},
	}
	var gotStandalone []struct{ url, alt string }
	for _, b := range doc.Blocks {
		if b.Kind == "image" {
			gotStandalone = append(gotStandalone, struct{ url, alt string }{b.URL, b.Text()})
		}
	}
	if len(gotStandalone) != len(wantStandalone) {
		t.Fatalf("standalone image blocks = %+v; want %+v", gotStandalone, wantStandalone)
	}
	for i, w := range wantStandalone {
		if gotStandalone[i] != w {
			t.Fatalf("standalone[%d] = %+v; want %+v", i, gotStandalone[i], w)
		}
	}

	// Inline images preserve surrounding text, dimensions, links, and table cell placement.
	var sawInlineText, sawLinkedBadges, sawTableImg, sawTrackedKeep, sawUnsafeFallback bool
	for _, b := range doc.Blocks {
		if b.Kind == "paragraph" && len(b.Runs) == 3 && b.Runs[0].Text == "前缀 " && b.Runs[1].IsImage() && b.Runs[2].Text == " 后缀" {
			img := b.Runs[1].Image
			if img.URL != "https://cdn.example.com/icon.png" || img.Alt != "ico" || img.Width != 20 || img.Height != 18 {
				t.Fatalf("inline image attrs = %+v", img)
			}
			sawInlineText = true
		}
		if b.Kind == "paragraph" && len(b.Runs) == 3 && b.Runs[0].IsImage() && b.Runs[2].IsImage() {
			if b.Runs[0].Image.URL == "https://cdn.example.com/badge.svg" && b.Runs[0].Style.Link == "https://example.com/ci" &&
				b.Runs[2].Image.URL == "https://cdn.example.com/b2.svg" && b.Runs[2].Style.Link == "" {
				sawLinkedBadges = true
			}
		}
		if b.Kind == "table" {
			cell := b.Children[0].Children[0]
			if len(cell.Runs) == 1 && cell.Runs[0].IsImage() && cell.Runs[0].Image.URL == "https://cdn.example.com/cell.png" {
				sawTableImg = true
			}
		}
		if b.Kind == "paragraph" && b.Text() == "keep" && len(b.Runs) == 1 && !b.Runs[0].IsImage() {
			sawTrackedKeep = true
		}
		if b.Kind == "paragraph" && b.Text() == "local-onlyrel-onlyxss" {
			for _, r := range b.Runs {
				if r.IsImage() || r.Style.Link != "" {
					t.Fatalf("non-remote/unsafe <img> leaked image or link: %+v", r)
				}
			}
			sawUnsafeFallback = true
		}
		if b.Kind == "code" && b.Text() != "line" {
			t.Fatalf("<pre> code block text = %q; want %q", b.Text(), "line")
		}
	}
	if !sawInlineText || !sawLinkedBadges || !sawTableImg || !sawTrackedKeep || !sawUnsafeFallback {
		t.Fatalf("missing expected blocks: inline=%v badges=%v table=%v track=%v fallback=%v\nblocks=%+v",
			sawInlineText, sawLinkedBadges, sawTableImg, sawTrackedKeep, sawUnsafeFallback, doc.Blocks)
	}

	md := ExportMarkdown(doc)
	for _, want := range []string{
		"![image.png](" + uuidURL + ")",
		"![lazy](https://cdn.example.com/lazy.webp)",
		"[![CI](https://cdn.example.com/badge.svg)](https://example.com/ci)",
		"| ![cell](https://cdn.example.com/cell.png) |",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("ExportMarkdown missing %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "[image.png](") && !strings.Contains(md, "![image.png](") {
		t.Fatalf("image degraded to markdown link:\n%s", md)
	}
}
