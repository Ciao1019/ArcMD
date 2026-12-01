package editor

import (
	"html"
	"strings"
)

// extractMarkdownPlain extracts searchable plain text and the frontmatter page
// icon in a single linear pass without constructing a Markdown AST or rich
// document tree, avoiding tens of megabytes of temporary allocations per
// thousand files during background workspace indexing.
func extractMarkdownPlain(source string) (text, icon string) {
	body := source
	if strings.HasPrefix(body, "\xef\xbb\xbf") {
		body = body[3:]
	}
	if strings.HasPrefix(body, "---\n") || strings.HasPrefix(body, "---\r\n") {
		body, icon = stripFrontmatterForSearch(body)
	}
	if body == "" {
		return "", icon
	}

	var out strings.Builder
	out.Grow(min(len(body), 64<<10))
	var lineBuf strings.Builder

	inFence := false
	var fenceChar byte
	fenceLen := 0
	inComment := false
	skipTag := "" // "script" or "style"

	writeLine := func(s string) {
		if s == "" {
			return
		}
		if out.Len() > 0 {
			out.WriteByte('\n')
		}
		out.WriteString(s)
	}

	rest := body
	for len(rest) > 0 {
		var rawLine string
		if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
			rawLine = rest[:nl]
			rest = rest[nl+1:]
		} else {
			rawLine = rest
			rest = ""
		}
		rawLine = strings.TrimSuffix(rawLine, "\r")

		if inFence {
			if isExtractClosingFence(rawLine, fenceChar, fenceLen) {
				inFence = false
				continue
			}
			writeLine(rawLine)
			continue
		}

		// Strip multi-line or inline HTML comments before interpreting syntax.
		line := rawLine
		if inComment || strings.Contains(line, "<!--") {
			line, inComment = stripHTMLCommentsLine(line, inComment)
		}
		if skipTag != "" {
			if idx := indexCaseInsensitive(line, "</"+skipTag+">"); idx >= 0 {
				line = line[idx+len(skipTag)+3:]
				skipTag = ""
			} else {
				continue
			}
		}

		if ch, n, ok := isExtractOpeningFence(line); ok {
			inFence = true
			fenceChar = ch
			fenceLen = n
			continue
		}

		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}

		// Check <style> / <script> blocks.
		if tag, after, opened := opensSkipTag(trimmed); opened {
			if endIdx := indexCaseInsensitive(after, "</"+tag+">"); endIdx >= 0 {
				trimmed = strings.TrimSpace(after[endIdx+len(tag)+3:])
				if trimmed == "" {
					continue
				}
			} else {
				skipTag = tag
				continue
			}
		}

		// Strip leading blockquote markers and GitHub alert markers (> [!NOTE]).
		hadQuote := false
		for strings.HasPrefix(trimmed, ">") {
			hadQuote = true
			trimmed = strings.TrimSpace(trimmed[1:])
		}
		if hadQuote && strings.HasPrefix(trimmed, "[!") {
			if end := strings.IndexByte(trimmed, ']'); end > 2 && !strings.ContainsAny(trimmed[:end], " \t") {
				trimmed = strings.TrimSpace(trimmed[end+1:])
			}
		}
		if trimmed == "" || isMarkdownRuleLine(trimmed) || isTableSeparatorLine(trimmed) {
			continue
		}

		// Strip ATX heading prefix ("# Heading" — never touches "#tag").
		trimmed = stripHeadingPrefix(trimmed)
		// Strip list and task markers ("- ", "* ", "+ ", "1. ", "- [x] ").
		trimmed = stripListPrefix(trimmed)
		if trimmed == "" {
			continue
		}

		lineBuf.Reset()
		cleanInlineMarkdown(&lineBuf, trimmed)
		cleaned := strings.TrimSpace(lineBuf.String())
		if cleaned != "" {
			writeLine(cleaned)
		}
	}
	return out.String(), icon
}

func stripFrontmatterForSearch(source string) (body, icon string) {
	nl := strings.IndexByte(source, '\n')
	if nl < 0 {
		return source, ""
	}
	pos := nl + 1
	for pos < len(source) {
		nextNL := strings.IndexByte(source[pos:], '\n')
		var line string
		var nextPos int
		if nextNL >= 0 {
			line = source[pos : pos+nextNL]
			nextPos = pos + nextNL + 1
		} else {
			line = source[pos:]
			nextPos = len(source)
		}
		line = strings.TrimSuffix(line, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "---" || trimmed == "..." {
			body = source[nextPos:]
			if strings.HasPrefix(body, "\r\n") {
				body = body[2:]
			} else if strings.HasPrefix(body, "\n") {
				body = body[1:]
			}
			return body, icon
		}
		if icon == "" && len(line) > 0 && line[0] != ' ' && line[0] != '\t' {
			if k, v, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(k) == "icon" {
				val := unquoteYAMLScalar(strings.TrimSpace(v))
				if val != "" && len(val) <= 32 && !strings.ContainsAny(val, "\n\r") {
					icon = val
				}
			}
		}
		pos = nextPos
	}
	return source, ""
}

func isExtractOpeningFence(line string) (byte, int, bool) {
	i := 0
	for i < len(line) && i < 3 && line[i] == ' ' {
		i++
	}
	if i >= len(line) || (line[i] != '`' && line[i] != '~') {
		return 0, 0, false
	}
	ch := line[i]
	j := i
	for j < len(line) && line[j] == ch {
		j++
	}
	n := j - i
	if n < 3 {
		return 0, 0, false
	}
	if ch == '`' && strings.IndexByte(line[j:], '`') >= 0 {
		return 0, 0, false
	}
	return ch, n, true
}

func isExtractClosingFence(line string, ch byte, minLen int) bool {
	i := 0
	for i < len(line) && i < 3 && line[i] == ' ' {
		i++
	}
	j := i
	for j < len(line) && line[j] == ch {
		j++
	}
	if j-i < minLen {
		return false
	}
	return strings.TrimSpace(line[j:]) == ""
}

func stripHTMLCommentsLine(line string, inComment bool) (string, bool) {
	var b strings.Builder
	s := line
	for len(s) > 0 {
		if inComment {
			end := strings.Index(s, "-->")
			if end < 0 {
				return b.String(), true
			}
			s = s[end+3:]
			inComment = false
			continue
		}
		start := strings.Index(s, "<!--")
		if start < 0 {
			b.WriteString(s)
			break
		}
		b.WriteString(s[:start])
		s = s[start+4:]
		inComment = true
	}
	return b.String(), inComment
}

func indexCaseInsensitive(s, needle string) int {
	if len(needle) == 0 || len(s) < len(needle) {
		return -1
	}
	first := needle[0]
	firstAlt := first
	if first >= 'a' && first <= 'z' {
		firstAlt = first - ('a' - 'A')
	}
	for i := 0; i <= len(s)-len(needle); i++ {
		if s[i] != first && s[i] != firstAlt {
			continue
		}
		if strings.EqualFold(s[i:i+len(needle)], needle) {
			return i
		}
	}
	return -1
}

func opensSkipTag(trimmed string) (tag, after string, ok bool) {
	if len(trimmed) < 7 || trimmed[0] != '<' {
		return "", "", false
	}
	for _, candidate := range []string{"style", "script"} {
		if len(trimmed) > len(candidate)+1 && strings.EqualFold(trimmed[1:1+len(candidate)], candidate) {
			next := trimmed[1+len(candidate)]
			if next == '>' || next == ' ' || next == '\t' {
				if gt := strings.IndexByte(trimmed, '>'); gt >= 0 {
					return candidate, trimmed[gt+1:], true
				}
			}
		}
	}
	return "", "", false
}

func isMarkdownRuleLine(trimmed string) bool {
	if len(trimmed) < 3 {
		return false
	}
	ch := trimmed[0]
	if ch != '-' && ch != '*' && ch != '_' {
		return false
	}
	count := 0
	for i := 0; i < len(trimmed); i++ {
		switch trimmed[i] {
		case ch:
			count++
		case ' ', '\t':
		default:
			return false
		}
	}
	return count >= 3
}

func isTableSeparatorLine(trimmed string) bool {
	if !strings.ContainsRune(trimmed, '-') || !strings.ContainsRune(trimmed, '|') {
		return false
	}
	dashes := 0
	for i := 0; i < len(trimmed); i++ {
		switch trimmed[i] {
		case '-', ':', '|', ' ', '\t':
			if trimmed[i] == '-' {
				dashes++
			}
		default:
			return false
		}
	}
	return dashes >= 2
}

func stripHeadingPrefix(s string) string {
	i := 0
	for i < len(s) && i < 6 && s[i] == '#' {
		i++
	}
	if i == 0 || i >= len(s) || (s[i] != ' ' && s[i] != '\t') {
		return s
	}
	s = strings.TrimSpace(s[i+1:])
	// Strip optional closing ATX hashes ("Heading ###").
	if n := len(s); n > 0 && s[n-1] == '#' {
		j := n - 1
		for j >= 0 && s[j] == '#' {
			j--
		}
		if j < 0 || s[j] == ' ' || s[j] == '\t' {
			s = strings.TrimSpace(s[:j+1])
		}
	}
	return s
}

func stripListPrefix(s string) string {
	if len(s) >= 2 && (s[0] == '-' || s[0] == '*' || s[0] == '+') && (s[1] == ' ' || s[1] == '\t') {
		rest := strings.TrimSpace(s[2:])
		if len(rest) >= 4 && rest[0] == '[' && rest[2] == ']' && (rest[1] == ' ' || rest[1] == 'x' || rest[1] == 'X') && (rest[3] == ' ' || rest[3] == '\t') {
			return strings.TrimSpace(rest[4:])
		}
		return rest
	}
	// Ordered list: "1. item" or "1) item".
	i := 0
	for i < len(s) && i < 9 && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i > 0 && i+1 < len(s) && (s[i] == '.' || s[i] == ')') && (s[i+1] == ' ' || s[i+1] == '\t') {
		return strings.TrimSpace(s[i+2:])
	}
	return s
}

func cleanInlineMarkdown(b *strings.Builder, s string) {
	emitSpace := func() {
		if b.Len() == 0 {
			return
		}
		// Avoid emitting duplicate consecutive spaces.
		if bs := b.String(); len(bs) > 0 && bs[len(bs)-1] != ' ' {
			b.WriteByte(' ')
		}
	}

	hasEntity := strings.IndexByte(s, '&') >= 0
	n := len(s)
	for i := 0; i < n; {
		ch := s[i]
		// Backslash escape of ASCII punctuation.
		if ch == '\\' && i+1 < n && isASCIIPunct(s[i+1]) {
			b.WriteByte(s[i+1])
			i += 2
			continue
		}
		// Keep [[wikilinks]] and ![[embeds]] intact so backlinks/embeds work identically.
		if ch == '!' && i+2 < n && s[i+1] == '[' && s[i+2] == '[' {
			if end := strings.Index(s[i+3:], "]]"); end >= 0 {
				b.WriteString(s[i : i+3+end+2])
				i += 3 + end + 2
				continue
			}
		}
		if ch == '[' && i+1 < n && s[i+1] == '[' {
			if end := strings.Index(s[i+2:], "]]"); end >= 0 {
				b.WriteString(s[i : i+2+end+2])
				i += 2 + end + 2
				continue
			}
		}
		// Markdown image ![alt](url) or link [label](url): keep alt/label, drop URL.
		if (ch == '!' && i+1 < n && s[i+1] == '[') || ch == '[' {
			labelStart := i + 1
			if ch == '!' {
				labelStart = i + 2
			}
			if closeBr := strings.IndexByte(s[labelStart:], ']'); closeBr >= 0 {
				afterBr := labelStart + closeBr + 1
				if afterBr < n && s[afterBr] == '(' {
					if closePar := findMatchingParen(s, afterBr); closePar > afterBr {
						label := s[labelStart : labelStart+closeBr]
						if label != "" {
							cleanInlineMarkdown(b, label)
						}
						i = closePar + 1
						continue
					}
				}
			}
		}
		// Strip inline HTML tags (<kbd>, <span ...>, <div ...>, <br>, <img>, etc.).
		if ch == '<' && i+1 < n && isHTMLTagStart(s[i+1]) {
			if gt := strings.IndexByte(s[i+1:], '>'); gt >= 0 {
				tagBody := s[i+1 : i+1+gt]
				if isSpaceSeparatingTag(tagBody) {
					emitSpace()
				}
				i += gt + 2
				continue
			}
		}
		// Strip inline data: URIs.
		if ch == 'd' && strings.HasPrefix(s[i:], "data:") {
			end := strings.IndexAny(s[i:], ") \t\"'>")
			if end < 0 {
				break
			}
			i += end
			continue
		}
		// Strip common emphasis/code/strikethrough delimiters.
		if ch == '`' {
			i++
			continue
		}
		if (ch == '*' || ch == '~') && i+1 < n && s[i+1] == ch {
			i += 2
			continue
		}
		if ch == '*' {
			// Skip markdown emphasis stars when not surrounded by spaces (like "2 * 3").
			prevSpace := i == 0 || s[i-1] == ' ' || s[i-1] == '\t'
			nextSpace := i+1 >= n || s[i+1] == ' ' || s[i+1] == '\t'
			if !(prevSpace && nextSpace) {
				i++
				continue
			}
		}
		// Table pipe separators.
		if ch == '|' {
			emitSpace()
			i++
			continue
		}
		// Decode basic HTML entities when present.
		if hasEntity && ch == '&' {
			if semi := strings.IndexByte(s[i:min(n, i+12)], ';'); semi > 1 {
				decoded := html.UnescapeString(s[i : i+semi+1])
				if decoded == "\u00a0" {
					emitSpace()
				} else {
					b.WriteString(decoded)
				}
				i += semi + 1
				continue
			}
		}
		b.WriteByte(ch)
		i++
	}
}

func isASCIIPunct(c byte) bool {
	return (c >= '!' && c <= '/') || (c >= ':' && c <= '@') || (c >= '[' && c <= '`') || (c >= '{' && c <= '~')
}

func isHTMLTagStart(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '/' || c == '!'
}

func isSpaceSeparatingTag(body string) bool {
	s := strings.TrimPrefix(strings.TrimSpace(body), "/")
	if idx := strings.IndexAny(s, " \t/"); idx >= 0 {
		s = s[:idx]
	}
	switch strings.ToLower(s) {
	case "br", "p", "div", "td", "th", "tr", "li", "h1", "h2", "h3", "h4", "h5", "h6", "summary", "details", "blockquote", "hr":
		return true
	}
	return false
}

func findMatchingParen(s string, openIdx int) int {
	depth := 0
	for i := openIdx; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}
