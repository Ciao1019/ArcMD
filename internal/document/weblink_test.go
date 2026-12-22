package document

import (
	"strings"
	"testing"
)

func TestWebLinkFileVersions(t *testing.T) {
	d := New()
	d.Blocks[0].Runs = []Run{{Text: "label", Style: Style{Link: "https://example.org"}}}
	legacy, err := d.EncodeFile()
	if err != nil || strings.Contains(legacy, `"web"`) || !strings.Contains(legacy, `"version": 15`) {
		t.Fatal(legacy, err)
	}
	d, err = Decode(legacy)
	if err != nil {
		t.Fatal(err)
	}
	d.Blocks[0].Runs[0].Style.Web = LinkDisplay{Card: true, Summary: "text"}.WebLink()
	saved, err := d.EncodeFile()
	if err != nil || !strings.Contains(saved, `"version": 20`) {
		t.Fatal(saved, err)
	}
	again, err := Decode(saved)
	if err != nil || !SameDocument(d, again) {
		t.Fatal(saved, err)
	}
	if _, err := Decode(strings.Replace(saved, `"version": 20`, `"version": 19`, 1)); err == nil {
		t.Fatal("card accepted as v19")
	}

	again.Blocks[0].Runs[0].Style.Web = WebLink{}
	if saved, err := again.EncodeFile(); err != nil || saved != legacy {
		t.Fatal("removed card requires newer version", err, saved)
	}
	d.Blocks[0].Runs[0].Style.Link = ""
	if err := d.Validate(); err == nil {
		t.Fatal("accepted card without link")
	}
}
