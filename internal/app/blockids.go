package app

import (
	"encoding/json"
	"slices"

	model "github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/editor"
)

// keepIDs gives the blocks that are in was too the IDs they have there, by
// which bookmarks find them. blocks come from Markdown, where they have none
// of their own. A block is the one with the same contents, or else the one that
// says the same, or, where only the words are others, the one that was between
// the same two neighbours. No two blocks get the same ID, with which the
// document could not be saved.
func keepIDs(blocks, was []*model.Block) {
	now, old := slices.Collect(editor.BookmarkBlocks(blocks)), slices.Collect(editor.BookmarkBlocks(was))
	at, taken := make([]int, len(now)), make([]bool, len(old))
	for i := range at {
		at[i] = -1
	}
	keep := func(i, j int) {
		taken[j] = true
		now[i].ID = old[j].ID
		keepIDs(now[i].Children, old[j].Children)
	}
	for _, key := range []func(*model.Block) string{blockContents, editor.BlockExcerpt} {
		same := map[string][]int{}
		for j, b := range old {
			if !taken[j] {
				k := key(b)
				same[k] = append(same[k], j)
			}
		}
		for i, b := range now {
			if at[i] >= 0 {
				continue
			}
			k := key(b)
			if js := same[k]; len(js) > 0 {
				// Of several, the one that follows what comes before.
				next := 0
				if i > 0 {
					next = max(0, slices.Index(js, at[i-1]+1))
				}
				at[i] = js[next]
				same[k] = slices.Delete(js, next, next+1)
				keep(i, at[i])
			}
		}
	}
	for i := 0; i < len(now); i++ {
		end, from, to := i, 0, len(old)
		for end < len(now) && at[end] < 0 {
			end++
		}
		if i > 0 {
			from = at[i-1] + 1
		}
		if end < len(now) {
			to = at[end]
		}
		if to-from == end-i {
			for k := range end - i {
				// Blocks that moved may be there as well, and then two of these
				// places have a neighbour in common.
				if !taken[from+k] && now[i+k].Kind == old[from+k].Kind {
					keep(i+k, from+k)
				}
			}
		}
		i = end
	}
}

// blockContents is all that a block has, besides its ID.
func blockContents(b *model.Block) string {
	b = b.Clone()
	var clear func(*model.Block)
	clear = func(b *model.Block) {
		b.ID = ""
		for _, c := range b.Children {
			clear(c)
		}
	}
	clear(b)
	text, _ := json.Marshal(b)
	return string(text)
}
