package svgnative

import (
	"encoding/xml"
	"io"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

func requireWellFormedXML(t *testing.T, s string) {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(s))
	for {
		if _, err := dec.Token(); err == io.EOF {
			return
		} else if err != nil {
			t.Fatalf("prepared SVG is not well-formed XML: %v\n%s", err, s)
		}
	}
}

func TestLooksLikeBlockSVG(t *testing.T) {
	for _, s := range []string{
		`<svg viewBox="0 0 10 10"><rect/></svg>`,
		"  <svg>\n</svg>  ",
		"<SVG width=\"10\"></svg>",
	} {
		if !LooksLikeBlockSVG(s) {
			t.Errorf("LooksLikeBlockSVG(%q) = false", s)
		}
	}
	for _, s := range []string{
		`<svgx></svgx>`, `text <svg></svg>`, `<svg></svg> trailing`,
		`<svg viewBox="0 0 10 10">`, `<img src="a.svg">`, "",
	} {
		if LooksLikeBlockSVG(s) {
			t.Errorf("LooksLikeBlockSVG(%q) = true", s)
		}
	}
}

func TestPrepareRepairsMalformedSVGAndReportsDesignSize(t *testing.T) {
	src := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 320 160">` +
		`<title>流程图</title>` +
		`<text x="10" y="30" font-family=""Microsoft YaHei","PingFang SC","Noto Sans SC",sans-serif">你好 &amp; 世界</text>` +
		`<rect x="0" y="0" width="320" height="160" fill="#fff"/></svg>`
	p, err := Prepare(src)
	if err != nil {
		t.Fatal(err)
	}
	if p.Width != 320 || p.Height != 160 {
		t.Fatalf("design size = %gx%g, want 320x160", p.Width, p.Height)
	}
	requireWellFormedXML(t, p.XML)
	for _, want := range []string{"<title>流程图</title>", "你好 &amp; 世界", `<rect`, `fill="#fff"`} {
		if !strings.Contains(p.XML, want) {
			t.Errorf("prepared SVG lost %q:\n%s", want, p.XML)
		}
	}
	if Title(src) != "流程图" {
		t.Errorf("Title = %q, want 流程图", Title(src))
	}
}

func TestPrepareFallsBackToExplicitWidthAndHeight(t *testing.T) {
	p, err := Prepare(`<svg width="240px" height="120"><rect width="10" height="10"/></svg>`)
	if err != nil {
		t.Fatal(err)
	}
	if p.Width != 240 || p.Height != 120 {
		t.Fatalf("design size = %gx%g, want 240x120", p.Width, p.Height)
	}
	if _, err := Prepare(`<svg width="100%" height="100%"><rect/></svg>`); err == nil {
		t.Fatal("percentage-only size without viewBox should be rejected")
	}
	if _, err := Prepare(`<svg viewBox="0 0 10 10"></svg><svg viewBox="0 0 20 20"></svg>`); err == nil {
		t.Fatal("two svg roots should be rejected")
	}
}

func TestPrepareStripsActiveContent(t *testing.T) {
	src := `<svg viewBox="0 0 10 10">` +
		`<script>alert(1)</script>` +
		`<foreignObject><div xmlns="http://www.w3.org/1999/xhtml">x</div></foreignObject>` +
		`<a href="javascript:alert(1)" onclick="alert(2)"><rect width="10" height="10" fill="red"/></a>` +
		`<animate attributeName="x" from="0" to="10"/></svg>`
	p, err := Prepare(src)
	if err != nil {
		t.Fatal(err)
	}
	requireWellFormedXML(t, p.XML)
	low := strings.ToLower(p.XML)
	for _, banned := range []string{"<script", "<foreignobject", "<animate", "onclick", "javascript:"} {
		if strings.Contains(low, banned) {
			t.Errorf("prepared SVG kept active content %q:\n%s", banned, p.XML)
		}
	}
	if !strings.Contains(p.XML, `fill="red"`) {
		t.Errorf("prepared SVG lost safe content:\n%s", p.XML)
	}
}

func TestPrepareRepairsQuotedURLReferences(t *testing.T) {
	src := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 50">` +
		`<defs><pattern id="p" width="10" height="10"><rect width="10" height="10" fill="#eee"/></pattern></defs>` +
		`<rect width="100%" height="100%" fill="url("#p")"/>` +
		`<rect x="1" y="1" width="10" height="10" fill="url('#p')"/></svg>`
	p, err := Prepare(src)
	if err != nil {
		t.Fatal(err)
	}
	requireWellFormedXML(t, p.XML)
	if got := strings.Count(p.XML, `fill="url(#p)"`); got != 2 {
		t.Fatalf("repaired pattern references = %d, want 2:\n%s", got, p.XML)
	}
	if strings.Contains(p.XML, "url(&quot;") || strings.Contains(p.XML, "url("+"\x22") {
		t.Fatalf("quoted url reference survived into prepared XML:\n%s", p.XML)
	}
	htmlXML, err := PrepareHTML(src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(htmlXML, `fill="url(#p)"`) || !strings.Contains(htmlXML, "<pattern") {
		t.Fatalf("PrepareHTML broke the pattern reference:\n%s", htmlXML)
	}
}

func TestPrepareHTMLMakesRootResponsive(t *testing.T) {
	xml, err := PrepareHTML(`<svg xmlns="http://www.w3.org/2000/svg" width="320" height="160" viewBox="0 0 320 160" style="display:block"><rect width="320" height="160" fill="#fff"/></svg>`)
	if err != nil {
		t.Fatal(err)
	}
	requireWellFormedXML(t, xml)
	rootEnd := strings.IndexByte(xml, '>')
	if rootEnd < 0 {
		t.Fatal("missing root tag")
	}
	root := xml[:rootEnd+1]
	for _, want := range []string{`width="100%"`, `height:auto`, `viewBox="0 0 320 160"`} {
		if !strings.Contains(root, want) {
			t.Errorf("responsive SVG missing %q: %s", want, xml)
		}
	}
	if strings.Contains(root, `height="160"`) || strings.Count(root, "width=") != 1 {
		t.Errorf("responsive SVG kept a fixed width/height attribute: %s", xml)
	}
	if strings.Count(strings.ToLower(root), "display:block") != 1 {
		t.Errorf("responsive SVG should declare display:block once: %s", root)
	}
}

func TestBakeNonScalingStrokes(t *testing.T) {
	src := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 50">` +
		`<path id="non" d="M0 0L10 10" stroke-width="1px" vector-effect="non-scaling-stroke"/>` +
		`<path id="plain" d="M0 0L20 20" stroke-width="2" vector-effect="none"/>` +
		`<path id="styled" d="M0 0L30 30" stroke-width="1.5" style="vector-effect: non-scaling-stroke"/>` +
		`<g id="group" stroke-width="2"><path id="inherit" d="M0 0L40 40" vector-effect="non-scaling-stroke"/></g>` +
		`</svg>`
	p, err := Prepare(src)
	if err != nil {
		t.Fatal(err)
	}
	baked, err := BakeNonScalingStrokes(p.XML, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	requireWellFormedXML(t, baked)
	ctx := &html.Node{Type: html.ElementNode, DataAtom: atom.Body, Data: "body"}
	nodes, err := html.ParseFragment(strings.NewReader(baked), ctx)
	if err != nil || len(nodes) != 1 {
		t.Fatalf("parse baked svg: %v", err)
	}
	attrs := map[string]map[string]string{}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			if id := attrFold(n, "", "id"); id != "" {
				attrs[id] = map[string]string{}
				for _, a := range n.Attr {
					attrs[id][a.Key] = a.Val
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(nodes[0])
	for id, want := range map[string]string{"non": "2", "plain": "2", "styled": "3", "inherit": ""} {
		if got := attrs[id]["stroke-width"]; got != want {
			t.Errorf("%s stroke-width = %q, want %q", id, got, want)
		}
	}
	if same, err := BakeNonScalingStrokes(p.XML, 1); err != nil || same != p.XML {
		t.Fatalf("scale 1 should return the same XML: err=%v", err)
	}
}
