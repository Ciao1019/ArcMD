package editor

import "github.com/Ciao1019/ArcMD/internal/document"

// Width changes do not change folded structure. Reuse folded and foldable
// lookups while the model is unchanged, relying on Engine's leaf index rather
// than duplicating every leaf struct in another map.
type layoutInputs struct {
	doc            *document.Document
	revision       uint64
	hidden         map[string]string
	foldable       map[string]bool
	headingNumbers map[string]string
}

func (in *layoutInputs) refresh(doc *document.Document, revision uint64, ready bool) {
	if ready && in.doc == doc && in.revision == revision {
		return
	}
	in.doc, in.revision = doc, revision
	in.hidden, in.foldable = doc.HiddenBlocks(), doc.FoldableBlocks()
	in.headingNumbers = headingNumbers(doc)
}
