package app

import (
	"strings"
	"testing"
)

// A link that names a folder leads to that file only. Prototypes and exported
// sites are full of files called index.html, so another file with the same
// name is not the one the link means.
func TestLinkToAMissingFileDoesNotOpenItsNamesake(t *testing.T) {
	a, tt := newTestApp(t)
	writePage(t, a, "Guide.md", "# Guide\n\nHome\n")
	writePage(t, a, "other/index.html", "<title>Other</title><p>Other</p>")
	writePage(t, a, "other/report.pdf", "%PDF-1.4\n")
	a.open("Guide.md")
	settle(tt)

	for _, link := range []string{"proto/index.html", "./proto/index.html#top", "/proto/index.html", "proto/report.pdf#page=2"} {
		a.notices = nil
		a.followLink(link)
		if len(a.notices) == 0 || !strings.Contains(a.notices[len(a.notices)-1], "找不到") {
			t.Errorf("followLink(%q) did not notify: notices=%v", link, a.notices)
		}
		settle(tt)
		if a.doc.rel != "Guide.md" {
			t.Errorf("followLink(%q) opened %q", link, a.doc.rel)
			a.open("Guide.md")
			settle(tt)
		}
	}
}

// A query is not a part of the file's name, "/" starts at the space's root, and
// a name without a folder still finds its file anywhere in the space.
func TestLinksOpenTheFileTheyName(t *testing.T) {
	a, tt := newTestApp(t)
	writePage(t, a, "notes/Guide.md", "# Guide\n\nHome\n")
	writePage(t, a, "a/index.html", "<title>A</title><p>A</p>")
	writePage(t, a, "proto/index.html", "<title>Proto</title><p>Proto</p>")
	writePage(t, a, "proto/my page.html", "<title>Page</title><p>Page</p>")
	writePage(t, a, "proto/report.pdf", "%PDF-1.4\n")

	for link, want := range map[string]string{
		"../proto/index.html":                "proto/index.html",
		"../proto/index.html?theme=dark#top": "proto/index.html",
		"/proto/index.html":                  "proto/index.html",
		"/proto/my%20page.html":              "proto/my page.html",
		"my%20page.html":                     "proto/my page.html",
		"../proto/report.pdf?v=2#page=1":     "proto/report.pdf",
		"/proto/report.pdf":                  "proto/report.pdf",
		"report.pdf":                         "proto/report.pdf",
	} {
		a.open("notes/Guide.md")
		settle(tt)
		a.followLink(link)
		settle(tt)
		if a.doc.rel != want {
			t.Errorf("followLink(%q) opened %q, want %q", link, a.doc.rel, want)
		}
	}
}

// The attachment folder is searched by name for what a page shows, but a link
// that names another folder is not of the namesake there.
func TestLinkDoesNotOpenANamesakeAmongAttachments(t *testing.T) {
	for _, folder := range []string{"files", "."} {
		a, tt := newTestApp(t)
		writePage(t, a, "notes/Guide.md", "# Guide\n\nHome\n")
		for _, name := range []string{"index.html", "deep/index.html", "deep/report.pdf", "Manual.pdf"} {
			writePage(t, a, "files/"+name, "%PDF-1.4\n")
		}
		a.state.ActiveSpace().SetAttachmentsDir(folder)

		links := map[string]string{
			"proto/index.html":          "",
			"../proto/index.html?a=1#b": "",
			"proto/report.pdf#page=2":   "",
			"assets/report.pdf":         "",
			"../files/index.html":       "files/index.html",
			"files/deep/report.pdf":     "files/deep/report.pdf",
			"report.pdf":                "files/deep/report.pdf",
		}
		if folder == "files" {
			// This is how the attachments were written before they had a folder.
			links["assets/Manual.pdf"] = "files/Manual.pdf"
			links["../assets/deep/report.pdf"] = "files/deep/report.pdf"
		}
		for link, want := range links {
			a.open("notes/Guide.md")
			settle(tt)
			a.notices = nil
			a.followLink(link)
			told := len(a.notices) > 0 && strings.Contains(a.notices[len(a.notices)-1], "找不到")
			settle(tt)
			if want == "" {
				if !told || a.doc.rel != "notes/Guide.md" {
					t.Errorf("folder %q: followLink(%q) opened %q, told %v", folder, link, a.doc.rel, told)
				}
			} else if a.doc.rel != want {
				t.Errorf("folder %q: followLink(%q) opened %q, want %q", folder, link, a.doc.rel, want)
			}
		}
	}
}

// A card opens the file that it shows, also one that only its name has found.
func TestCardOpensTheFileItShows(t *testing.T) {
	a, tt := newTestApp(t)
	writePage(t, a, "notes/Guide.md", "# Guide\n\nHome\n")
	writePage(t, a, "files/deep/100% report.pdf", "%PDF-1.4\n")
	writePage(t, a, "files/deep/index.html", "<title>Page</title><p>Page</p>")
	a.state.ActiveSpace().SetAttachmentsDir("files")

	for url, want := range map[string]string{
		"proto/100%25%20report.pdf#page=1": "files/deep/100% report.pdf",
		"proto/index.html#top":             "files/deep/index.html",
	} {
		a.open("notes/Guide.md")
		settle(tt)
		opts := a.editorOptionsFor(800, false, a.doc)
		if strings.Contains(url, ".pdf") {
			opts.OpenPDF(url, false)
		} else {
			opts.OpenBook(url, false)
		}
		settle(tt)
		if a.doc.rel != want {
			t.Errorf("the card of %q opened %q, want %q", url, a.doc.rel, want)
		}
	}
}
