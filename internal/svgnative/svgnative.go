// Package svgnative prepares inline and file SVG markup for ArcMD's native
// renderer and exporters. It repairs the malformed attributes commonly left by
// HTML-to-SVG converters and strips active content, without touching the
// original Markdown source kept for lossless round-trips.
package svgnative

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Prepared is SVG markup ready for a strict XML SVG parser, together with the
// design size used to lay it out before its vector tree is parsed.
type Prepared struct {
	XML           string
	Width, Height float64
}

// LooksLikeBlockSVG reports whether markup is syntactically one standalone
// block-level <svg>…</svg> element. It does not validate the markup; Prepare
// does that.
func LooksLikeBlockSVG(markup string) bool {
	trimmed := strings.TrimSpace(markup)
	if len(trimmed) < len("<svg></svg>") {
		return false
	}
	lower := strings.ToLower(trimmed)
	if !strings.HasPrefix(lower, "<svg") || !strings.HasSuffix(lower, "</svg>") {
		return false
	}
	next := trimmed[4]
	return isSpace(next) || next == '>' || next == '/'
}

// Title returns the first <title> text inside markup, trimmed for use as an
// accessible name or export fallback. It is best-effort and never returns
// SVG source or path data.
func Title(markup string) string {
	ctx := &html.Node{Type: html.ElementNode, DataAtom: atom.Body, Data: "body"}
	nodes, err := html.ParseFragment(strings.NewReader(markup), ctx)
	if err != nil {
		return ""
	}
	var walk func(*html.Node) string
	walk = func(n *html.Node) string {
		if n.Type == html.ElementNode && n.DataAtom == atom.Title {
			var text strings.Builder
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if c.Type == html.TextNode {
					text.WriteString(c.Data)
				}
			}
			return strings.TrimSpace(text.String())
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if s := walk(c); s != "" {
				return s
			}
		}
		return ""
	}
	for _, n := range nodes {
		if s := walk(n); s != "" {
			s = strings.Join(strings.Fields(s), " ")
			r := []rune(s)
			if len(r) > 200 {
				s = string(r[:200]) + "…"
			}
			return s
		}
	}
	return ""
}

// Prepare repairs one block-level <svg>…</svg> element. It parses with the
// tolerant HTML5 parser, removes active content (scripts, event handlers,
// foreignObject and scripting URLs), re-serializes well-formed XML, and reads
// the viewBox (or explicit width/height) for layout. A malformed attribute
// such as font-family=""PingFang SC",sans-serif" in the source is dropped or
// normalized instead of keeping the document from rendering at all.
func Prepare(markup string) (Prepared, error) {
	return prepare(markup, false)
}

// PrepareHTML returns sanitized SVG markup whose root fills the surrounding
// column in an exported HTML page, keeping its aspect ratio through viewBox.
func PrepareHTML(markup string) (string, error) {
	p, err := prepare(markup, true)
	if err != nil {
		return "", err
	}
	return p.XML, nil
}

// BakeNonScalingStrokes returns prepared XML with vector-effect="non-scaling-
// stroke" strokes compensated for scale. MyGo ignores vector-effect, so a
// stroke of 1 design unit would shrink with the viewBox; dividing its width by
// scale makes the rendered stroke stay at its design width. Only elements that
// declare their own stroke-width are changed, which avoids leaking a scaled
// width into children through SVG's stroke-width inheritance. scale is the
// rendered display width divided by the SVG's viewBox width.
func BakeNonScalingStrokes(xml string, scale float64) (string, error) {
	if !(scale > 0) || isBadFloat(scale) || scale == 1 || !strings.Contains(xml, "non-scaling-stroke") {
		return xml, nil
	}
	ctx := &html.Node{Type: html.ElementNode, DataAtom: atom.Body, Data: "body"}
	nodes, err := html.ParseFragment(strings.NewReader(xml), ctx)
	if err != nil {
		return "", fmt.Errorf("svgnative: parsing prepared svg: %w", err)
	}
	var root *html.Node
	for _, n := range nodes {
		if n.Type == html.ElementNode && n.DataAtom == atom.Svg {
			root = n
			break
		}
	}
	if root == nil {
		return "", errors.New("svgnative: prepared markup has no svg root")
	}
	bakeNonScalingStrokes(root, scale)
	var out strings.Builder
	out.Grow(len(xml) + 64)
	writeSVGNode(&out, root)
	return out.String(), nil
}

func bakeNonScalingStrokes(n *html.Node, scale float64) {
	if n.Type == html.ElementNode && hasNonScalingStroke(n) {
		if raw := attrFold(n, "", "stroke-width"); raw != "" {
			if v, ok := parseSVGLength(raw); ok && v > 0 {
				setAttrFold(n, "stroke-width", strconv.FormatFloat(v/scale, 'f', -1, 64))
			}
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		bakeNonScalingStrokes(c, scale)
	}
}

func hasNonScalingStroke(n *html.Node) bool {
	if strings.EqualFold(strings.TrimSpace(attrFold(n, "", "vector-effect")), "non-scaling-stroke") {
		return true
	}
	style := strings.ToLower(strings.ReplaceAll(attrFold(n, "", "style"), " ", ""))
	return strings.Contains(style, "vector-effect:non-scaling-stroke")
}

func setAttrFold(n *html.Node, key, value string) {
	for i := range n.Attr {
		if n.Attr[i].Namespace == "" && strings.EqualFold(n.Attr[i].Key, key) {
			n.Attr[i].Val = value
			return
		}
	}
	n.Attr = append(n.Attr, html.Attribute{Key: key, Val: value})
}

func prepare(markup string, forHTML bool) (Prepared, error) {
	trimmed := strings.TrimSpace(markup)
	if !LooksLikeBlockSVG(trimmed) {
		return Prepared{}, errors.New("svgnative: not a standalone block-level svg")
	}
	trimmed = repairQuotedURLs(trimmed)
	ctx := &html.Node{Type: html.ElementNode, DataAtom: atom.Body, Data: "body"}
	nodes, err := html.ParseFragment(strings.NewReader(trimmed), ctx)
	if err != nil {
		return Prepared{}, fmt.Errorf("svgnative: parsing svg: %w", err)
	}
	var root *html.Node
	for _, n := range nodes {
		switch {
		case n.Type == html.TextNode && strings.TrimSpace(n.Data) == "":
			continue
		case n.Type == html.CommentNode:
			continue
		case n.Type == html.ElementNode && n.DataAtom == atom.Svg:
			if root != nil {
				return Prepared{}, errors.New("svgnative: markup has more than one svg root")
			}
			root = n
		default:
			return Prepared{}, errors.New("svgnative: markup has content outside the svg root")
		}
	}
	if root == nil {
		return Prepared{}, errors.New("svgnative: no svg root")
	}
	width, height, err := designSize(root)
	if err != nil {
		return Prepared{}, err
	}
	if !validXMLName(root.Data) {
		return Prepared{}, fmt.Errorf("svgnative: invalid root element %q", root.Data)
	}
	sanitizeTree(root)
	ensureRootNamespaces(root)
	if forHTML {
		makeResponsiveRoot(root, width, height)
	}
	var out strings.Builder
	out.Grow(len(trimmed) + 64)
	writeSVGNode(&out, root)
	if out.Len() == 0 {
		return Prepared{}, errors.New("svgnative: empty svg after sanitizing")
	}
	return Prepared{XML: out.String(), Width: width, Height: height}, nil
}

// repairQuotedURLs rewrites quoted fragment references inside url(...) such as
// fill="url("#grid")" (a common HTML-to-SVG generator slip) into url(#grid).
// Without this the HTML5 parser ends the attribute at the inner quote and
// leaves fill="url(", which native SVG parsers treat as an invalid paint and
// fall back to opaque black. Only quoted references that start with '#' are
// touched, and the replacement is valid in both attributes and CSS.
func repairQuotedURLs(markup string) string {
	lower := strings.ToLower(markup)
	if !strings.Contains(lower, "url(") {
		return markup
	}
	var out strings.Builder
	out.Grow(len(markup))
	for i := 0; i < len(markup); {
		rel := strings.Index(lower[i:], "url(")
		if rel < 0 {
			out.WriteString(markup[i:])
			break
		}
		start := i + rel
		out.WriteString(markup[i : start+4])
		j := start + 4
		for j < len(markup) && isSpace(markup[j]) {
			j++
		}
		quote := byte(0)
		if j < len(markup) && (markup[j] == '"' || markup[j] == '\'') {
			quote = markup[j]
			j++
		}
		if quote != 0 && j < len(markup) && markup[j] == '#' {
			k := j + 1
			for k < len(markup) && markup[k] != quote {
				k++
			}
			if k < len(markup) {
				m := k + 1
				for m < len(markup) && isSpace(markup[m]) {
					m++
				}
				if m < len(markup) && markup[m] == ')' {
					out.WriteString(markup[j:k])
					out.WriteByte(')')
					i = m + 1
					continue
				}
			}
		}
		out.WriteString(markup[start+4 : j])
		i = j
	}
	return out.String()
}

func makeResponsiveRoot(root *html.Node, width, height float64) {
	attrs := make([]html.Attribute, 0, len(root.Attr)+3)
	style := ""
	hasViewBox := false
	for _, a := range root.Attr {
		if a.Namespace == "" {
			switch strings.ToLower(a.Key) {
			case "width", "height":
				continue
			case "style":
				style = a.Val
			case "viewbox":
				hasViewBox = true
			}
		}
		attrs = append(attrs, a)
	}
	root.Attr = attrs
	root.Attr = append(root.Attr, html.Attribute{Key: "width", Val: "100%"})
	if !hasViewBox {
		root.Attr = append(root.Attr, html.Attribute{Key: "viewBox", Val: fmt.Sprintf("0 0 %g %g", width, height)})
	}
	extra := []string{"max-width:100%", "height:auto", "margin:1em auto"}
	if !strings.Contains(strings.ReplaceAll(strings.ToLower(style), " ", ""), "display:block") {
		extra = append([]string{"display:block"}, extra...)
	}
	if strings.TrimSpace(style) == "" {
		style = strings.Join(extra, ";")
	} else {
		style = strings.TrimRight(style, "; ") + ";" + strings.Join(extra, ";")
	}
	replaced := false
	for i := range root.Attr {
		if root.Attr[i].Namespace == "" && strings.EqualFold(root.Attr[i].Key, "style") {
			root.Attr[i].Val = style
			replaced = true
			break
		}
	}
	if !replaced {
		root.Attr = append(root.Attr, html.Attribute{Key: "style", Val: style})
	}
}

func designSize(root *html.Node) (float64, float64, error) {
	if vb := attrFold(root, "", "viewBox"); vb != "" {
		fields := strings.FieldsFunc(vb, func(r rune) bool {
			return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == ','
		})
		if len(fields) == 4 {
			vals := make([]float64, 4)
			ok := true
			for i, f := range fields {
				v, err := strconv.ParseFloat(f, 64)
				if err != nil {
					ok = false
					break
				}
				vals[i] = v
			}
			if ok && vals[2] > 0 && vals[3] > 0 && !isBadFloat(vals[2]) && !isBadFloat(vals[3]) {
				return vals[2], vals[3], nil
			}
		}
	}
	w, okW := parseSVGLength(attrFold(root, "", "width"))
	h, okH := parseSVGLength(attrFold(root, "", "height"))
	if okW && okH && w > 0 && h > 0 && !isBadFloat(w) && !isBadFloat(h) {
		return w, h, nil
	}
	return 0, 0, errors.New("svgnative: svg has no positive viewBox, width, or height")
}

func isBadFloat(v float64) bool {
	return v != v || v > 1e9 || v < -1e9
}

func parseSVGLength(raw string) (float64, bool) {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" || strings.HasSuffix(s, "%") {
		return 0, false
	}
	if strings.HasSuffix(s, "px") {
		s = strings.TrimSuffix(s, "px")
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func attrFold(n *html.Node, namespace, key string) string {
	for _, a := range n.Attr {
		if a.Namespace == namespace && strings.EqualFold(a.Key, key) {
			return a.Val
		}
	}
	return ""
}

func sanitizeTree(n *html.Node) {
	sanitizeAttrs(n)
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		switch c.Type {
		case html.ElementNode:
			if dropSVGElement(c.Data) || !validXMLName(c.Data) {
				n.RemoveChild(c)
				c = next
				continue
			}
			sanitizeTree(c)
		case html.CommentNode, html.DoctypeNode:
			n.RemoveChild(c)
		}
		c = next
	}
}

func sanitizeAttrs(n *html.Node) {
	kept := n.Attr[:0]
	for _, a := range n.Attr {
		name := xmlAttrName(a)
		if name == "" {
			continue
		}
		lower := strings.ToLower(name)
		if strings.HasPrefix(lower, "on") {
			continue
		}
		if (lower == "href" || lower == "xlink:href" || lower == "src") && isScriptURL(a.Val) {
			continue
		}
		kept = append(kept, a)
	}
	n.Attr = kept
}

func dropSVGElement(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "script", "foreignobject", "iframe", "object", "embed", "video", "audio", "canvas",
		"animate", "animatemotion", "animatetransform", "animatecolor", "set",
		"handler", "listener":
		return true
	}
	return false
}

func isScriptURL(raw string) bool {
	s := strings.ToLower(strings.TrimSpace(raw))
	for len(s) > 0 && s[0] <= ' ' {
		s = s[1:]
	}
	return strings.HasPrefix(s, "javascript:") || strings.HasPrefix(s, "vbscript:") || strings.HasPrefix(s, "data:text/html")
}

func ensureRootNamespaces(root *html.Node) {
	hasDefault := false
	hasXLink := false
	hasXLinkNS := false
	for _, a := range root.Attr {
		if a.Namespace == "" && strings.EqualFold(a.Key, "xmlns") {
			hasDefault = true
		}
		if a.Namespace == "xmlns" && strings.EqualFold(a.Key, "xlink") {
			hasXLinkNS = true
		}
		if a.Namespace == "xlink" {
			hasXLink = true
		}
	}
	if !hasDefault {
		root.Attr = append(root.Attr, html.Attribute{Key: "xmlns", Val: "http://www.w3.org/2000/svg"})
	}
	if hasXLink && !hasXLinkNS {
		root.Attr = append(root.Attr, html.Attribute{Namespace: "xmlns", Key: "xlink", Val: "http://www.w3.org/1999/xlink"})
	}
}

func xmlAttrName(a html.Attribute) string {
	key := a.Key
	if key == "" || !validXMLName(key) {
		return ""
	}
	switch a.Namespace {
	case "":
		return key
	case "xml":
		return "xml:" + key
	case "xmlns":
		if strings.EqualFold(key, "xmlns") {
			return "xmlns"
		}
		return "xmlns:" + key
	case "xlink":
		return "xlink:" + key
	default:
		// x/net/html uses prefixes for foreign attributes, but if another
		// namespace URI appears, keep only a valid local name.
		if i := strings.LastIndexByte(key, ':'); i >= 0 {
			key = key[i+1:]
		}
		if validXMLName(key) {
			return key
		}
		return ""
	}
}

func validXMLName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		if i == 0 {
			if r != '_' && r != ':' && !unicode.IsLetter(r) {
				return false
			}
			continue
		}
		if r != '_' && r != ':' && r != '-' && r != '.' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return utf8.ValidString(name)
}

func writeSVGNode(b *strings.Builder, n *html.Node) {
	switch n.Type {
	case html.TextNode:
		writeXMLText(b, n.Data)
	case html.ElementNode:
		if !validXMLName(n.Data) || dropSVGElement(n.Data) {
			return
		}
		b.WriteByte('<')
		b.WriteString(n.Data)
		for _, a := range n.Attr {
			name := xmlAttrName(a)
			if name == "" {
				continue
			}
			b.WriteByte(' ')
			b.WriteString(name)
			b.WriteString(`="`)
			writeXMLAttr(b, a.Val)
			b.WriteByte('"')
		}
		if n.FirstChild == nil {
			b.WriteString("/>")
			return
		}
		b.WriteByte('>')
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			writeSVGNode(b, c)
		}
		b.WriteString("</")
		b.WriteString(n.Data)
		b.WriteByte('>')
	}
}

func writeXMLText(b *strings.Builder, s string) {
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		default:
			if r == '\t' || r == '\n' || r == '\r' || r >= 0x20 {
				b.WriteRune(r)
			}
		}
	}
}

func writeXMLAttr(b *strings.Builder, s string) {
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '"':
			b.WriteString("&quot;")
		case '\t':
			b.WriteString("&#9;")
		case '\n':
			b.WriteString("&#10;")
		case '\r':
			b.WriteString("&#13;")
		default:
			if r >= 0x20 {
				b.WriteRune(r)
			}
		}
	}
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}

// StaticReducedMotion returns data with every @media block that only tests
// prefers-reduced-motion: reduce unwrapped in place. MyGo draws one still frame
// and does not evaluate that media query; the SVG's own reduced-motion rules
// are its intended still frame. The input is never modified and other media
// queries, comments, strings, and malformed blocks are left untouched.
func StaticReducedMotion(data []byte) []byte {
	if indexFoldBytes(data, "prefers-reduced-motion") < 0 {
		return data
	}
	var out []byte
	last := 0
	for search := 0; search < len(data); {
		rel := indexFoldBytes(data[search:], "<style")
		if rel < 0 {
			break
		}
		open := search + rel
		after := open + len("<style")
		if after >= len(data) || !(isStyleSpace(data[after]) || data[after] == '>' || data[after] == '/') {
			search = after
			continue
		}
		tagEnd := findTagEnd(data, after)
		if tagEnd < 0 {
			break
		}
		contentStart := tagEnd + 1
		closeRel := indexFoldBytes(data[contentStart:], "</style")
		if closeRel < 0 {
			break
		}
		closeStart := contentStart + closeRel
		afterClose := closeStart + len("</style")
		if afterClose < len(data) && !(isStyleSpace(data[afterClose]) || data[afterClose] == '>') {
			search = afterClose
			continue
		}
		if body, changed := unwrapReducedMotionCSS(data[contentStart:closeStart]); changed {
			if out == nil {
				out = make([]byte, 0, len(data))
			}
			out = append(out, data[last:contentStart]...)
			out = append(out, body...)
			last = closeStart
		}
		closeTagEnd := findTagEnd(data, afterClose)
		if closeTagEnd < 0 {
			break
		}
		search = closeTagEnd + 1
	}
	if out == nil {
		return data
	}
	out = append(out, data[last:]...)
	return out
}

// unwrapReducedMotionCSS copies css, removing the @media prelude and braces of
// reduced-motion-only blocks and keeping their contents.
func unwrapReducedMotionCSS(css []byte) ([]byte, bool) {
	var out []byte
	from := 0
	for i := 0; i < len(css); {
		switch {
		case hasPrefixAt(css, i, "/*"):
			end := bytes.Index(css[i+2:], []byte("*/"))
			if end < 0 {
				return css, false
			}
			i += 2 + end + 2
			continue
		case css[i] == '\'' || css[i] == '"':
			i = skipCSSString(css, i)
			continue
		case hasPrefixAt(css, i, "@media") && (i+6 == len(css) || !isCSSIdent(css[i+6])):
			open := cssMediaBlockStart(css, i+6)
			if open >= 0 && onlyReducedMotionMedia(css[i+6:open]) {
				close := cssMatchingBrace(css, open)
				if close < 0 {
					return css, false
				}
				if out == nil {
					out = make([]byte, 0, len(css))
				}
				out = append(out, css[from:i]...)
				out = append(out, css[open+1:close]...)
				from = close + 1
				i = close + 1
				continue
			}
		}
		i++
	}
	if out == nil {
		return css, false
	}
	out = append(out, css[from:]...)
	return out, true
}

func cssMediaBlockStart(css []byte, start int) int {
	for i := start; i < len(css); {
		switch {
		case hasPrefixAt(css, i, "/*"):
			end := bytes.Index(css[i+2:], []byte("*/"))
			if end < 0 {
				return -1
			}
			i += 2 + end + 2
		case css[i] == '\'' || css[i] == '"':
			i = skipCSSString(css, i)
		case css[i] == '{':
			return i
		case css[i] == ';' || css[i] == '}':
			return -1
		default:
			i++
		}
	}
	return -1
}

func onlyReducedMotionMedia(prelude []byte) bool {
	compact := make([]byte, 0, len(prelude))
	for _, c := range prelude {
		if isStyleSpace(c) {
			continue
		}
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		compact = append(compact, c)
	}
	s := string(compact)
	for _, prefix := range []string{"onlyscreenand", "screenand", "onlyalland", "alland"} {
		if len(s) > len(prefix) && s[:len(prefix)] == prefix {
			s = s[len(prefix):]
			break
		}
	}
	return s == "(prefers-reduced-motion:reduce)" || s == "(prefers-reduced-motion)"
}

func cssMatchingBrace(css []byte, open int) int {
	depth := 0
	for i := open; i < len(css); {
		switch {
		case hasPrefixAt(css, i, "/*"):
			end := bytes.Index(css[i+2:], []byte("*/"))
			if end < 0 {
				return -1
			}
			i += 2 + end + 2
		case css[i] == '\'' || css[i] == '"':
			i = skipCSSString(css, i)
		case css[i] == '{':
			depth++
			i++
		case css[i] == '}':
			depth--
			if depth == 0 {
				return i
			}
			i++
		default:
			i++
		}
	}
	return -1
}

// skipCSSString returns the index just past the CSS string starting at i.
func skipCSSString(css []byte, i int) int {
	quote := css[i]
	i++
	for i < len(css) {
		switch css[i] {
		case '\\':
			i += 2
		case quote:
			return i + 1
		default:
			i++
		}
	}
	return i
}

// findTagEnd returns the index of the '>' ending an XML tag, ignoring '>'
// inside quoted attribute values.
func findTagEnd(data []byte, start int) int {
	var quote byte
	for i := start; i < len(data); i++ {
		switch {
		case quote != 0:
			if data[i] == quote {
				quote = 0
			}
		case data[i] == '\'' || data[i] == '"':
			quote = data[i]
		case data[i] == '>':
			return i
		}
	}
	return -1
}

func isStyleSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}

func isCSSIdent(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_'
}

// indexFoldBytes finds needle (ASCII lowercase) in b, ignoring ASCII case.
func indexFoldBytes(b []byte, needle string) int {
	if len(needle) == 0 {
		return 0
	}
	if len(needle) > len(b) {
		return -1
	}
	for i := 0; i+len(needle) <= len(b); i++ {
		match := true
		for j := 0; j < len(needle); j++ {
			c := b[i+j]
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			if c != needle[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

func hasPrefixAt(b []byte, at int, prefix string) bool {
	if at < 0 || at+len(prefix) > len(b) {
		return false
	}
	for j := 0; j < len(prefix); j++ {
		c := b[at+j]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		p := prefix[j]
		if p >= 'A' && p <= 'Z' {
			p += 'a' - 'A'
		}
		if c != p {
			return false
		}
	}
	return true
}
