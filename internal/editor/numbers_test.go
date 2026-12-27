package editor

import ()

// numbered are the headings and list items of e with their numbers.
func numbered(e *Editor) (out []string) {
	for _, r := range e.rows {
		b := r.leaf.Block
		if n := e.layoutInputs.headingNumbers[b.ID]; n != "" {
			out = append(out, n+" "+b.Text())
		}
		if b.Kind == "numbered" {
			out = append(out, e.numberedMarkerLabel(r)+" "+b.Text())
		}
	}
	return out
}
