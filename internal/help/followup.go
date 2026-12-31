package help

import (
	"slices"
	"strings"
)

// NextPassage handles short offline follow-ups using just the last citation.
// A failed attempt is different from asking for the following section. For
// example someone who already checked Recently Deleted needs other places
// to look, not instructions for restoring part of a document.
func NextPassage(text, path string, line int) (Match, bool) {
	q := normalize(limited(text))
	a := Lookup(path)
	if a == nil || a.ID == "release" || !a.Range(line, line) || !followUp(q) {
		return Match{}, false
	}
	current := slices.Index(a.Sections, a.SectionAt(line))
	if current < 0 {
		return Match{}, false
	}
	lang, _, ok := strings.Cut(strings.TrimPrefix(path, Prefix), "/")
	if !ok {
		return Match{}, false
	}
	passage := func(id string, i int) (Match, bool) {
		page := Lookup(Prefix + lang + "/" + id)
		if page == nil || i < 0 || i >= len(page.Sections) {
			return Match{}, false
		}
		return Match{Article: page, Section: page.Sections[i]}, true
	}
	switch {
	case containsAny(q, "第二步") || anyTerm(q, "step 2", "second step"):
		return passage(a.ID, 1)
	case containsAny(q, "第三步") || anyTerm(q, "step 3", "third step"):
		return passage(a.ID, 2)
	case containsAny(q, "然后呢", "然後呢", "接下来", "接下來", "下一步") || anyTerm(q, "and then", "next step"):
		if current+1 < len(a.Sections) {
			return passage(a.ID, current+1)
		}
	case containsAny(q, "还是不行", "還是不行", "还有别的", "還有別的", "找不到这个", "找不到這個", "找不到入口", "还是没用", "還是沒用", "试过了", "試過了") ||
		anyTerm(q, "still not", "still can't", "that didn't work"):
		switch a.ID {
		case "recovery", "history", "plugins", "export", "diagrams", "reading", "updates", "database":
			if current < 2 {
				return passage(a.ID, 2)
			}
		case "model", "assistant":
			return passage("model-errors", 0)
		case "model-errors":
			if current < 2 {
				return passage(a.ID, 2)
			}
		case "cloud":
			return passage("sync-errors", 1)
		case "images":
			return passage("pictures", 0)
		case "pictures":
			if current < 2 {
				return passage(a.ID, current+1)
			}
		case "navigation":
			if current == 1 {
				return passage("keyboard", 0)
			}
			if current == 0 {
				return passage(a.ID, 2)
			}
		case "acp", "keyboard":
			if current == 0 {
				return passage(a.ID, 1)
			}
		}
	default:
		return Match{}, false
	}
	if a.ID == "support" {
		return passage("support", 2)
	}
	return passage("support", 1)
}
