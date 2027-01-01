package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/app"
)

// An edit without content changes what it names or fails. It never empties the
// document.
func TestDocEditWithoutContent(t *testing.T) {
	base := t.TempDir()
	cfg := app.Config{ConfigDir: filepath.Join(base, "config"), DocumentsDir: filepath.Join(base, "spaces")}
	runTestCLI(t, cfg, "", "space", "create", "Work", "-switch")
	file := filepath.Join(base, "spaces", "Work", "Plan.md")
	const before = "# Plan\n\nImportant text.\n"
	for _, tc := range []struct {
		stdin string
		args  []string
		want  string // before, and a failure, when empty
	}{
		{"", []string{"-icon", "🚀"}, "---\nicon: 🚀\n---\n\n" + before},
		{"", []string{"-goal", "500"}, "---\ngoal: 500\n---\n\n" + before},
		{"", []string{"-frontmatter", `{"status":"active"}`}, "---\nstatus: active\n---\n\n" + before},
		{"", []string{"-old", "Important", "-new", "Critical"}, "# Plan\n\nCritical text.\n"},
		{"", []string{"-old", "Important "}, "# Plan\n\ntext.\n"},
		{"", nil, ""},
		{"", []string{"-mode", "replace"}, ""},
		{"", []string{"-mode", "replace", "-old", "Important", "-new", "Critical"}, ""},
		{"", []string{"-mode", "replace", "-icon", "🚀"}, ""},
		{"", []string{"-content", "New"}, "New\n"},
		{"New", []string{"-stdin"}, "New\n"},
		{"", []string{"-content", ""}, "\n"}, // emptied on purpose
		{"", []string{"-mode", "replace", "-content", "", "-icon", "🚀"}, "---\nicon: 🚀\n---\n\n"},
		{"", []string{"-stdin", "-icon", "🚀"}, "---\nicon: 🚀\n---\n\n" + before},
	} {
		if err := os.WriteFile(file, []byte(before), 0o644); err != nil {
			t.Fatal(err)
		}
		_, errStr, code := runTestCLI(t, cfg, tc.stdin, append([]string{"doc", "edit", "Plan.md"}, tc.args...)...)
		want := tc.want
		if want == "" {
			want = before
		}
		if got, _ := os.ReadFile(file); string(got) != want || (code == 0) != (tc.want != "") {
			t.Errorf("%q: exit %d, %s, the document is %q, want %q", tc.args, code, strings.TrimSpace(errStr), got, want)
		}
	}
}

func TestMCPDocEditWithoutContent(t *testing.T) {
	base := t.TempDir()
	cfg := app.Config{ConfigDir: filepath.Join(base, "config"), DocumentsDir: filepath.Join(base, "spaces")}
	runTestCLI(t, cfg, "", "space", "create", "Work", "-switch")
	file := filepath.Join(base, "spaces", "Work", "Plan.md")
	const before = "# Plan\n\nImportant text.\n"
	for args, want := range map[string]string{
		`{"path":"Plan.md","icon":"🚀"}`:                                               "---\nicon: 🚀\n---\n\n" + before,
		`{"path":"Plan.md","mode":"replace","oldText":"Important","newText":"Vital"}`: before,
		`{"path":"Plan.md","mode":"replace"}`:                                         before,
		`{"path":"Plan.md"}`:                                                          before,
		// Some clients fill the arguments they do not use with empty strings.
		`{"path":"Plan.md","mode":"","content":"","oldText":"Important","newText":"Vital"}`:        "# Plan\n\nVital text.\n",
		`{"path":"Plan.md","content":"","oldText":"","newText":"","icon":"🚀"}`:                     "---\nicon: 🚀\n---\n\n" + before,
		`{"path":"Plan.md","content":"","oldText":"","newText":"Vital"}`:                           before,
		`{"path":"Plan.md","mode":"replace","content":"","oldText":"Important","newText":"Vital"}`: before,
	} {
		if err := os.WriteFile(file, []byte(before), 0o644); err != nil {
			t.Fatal(err)
		}
		out, _, _ := runTestCLI(t, cfg, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"doc_edit","arguments":`+args+"}}\n", "mcp")
		if got, _ := os.ReadFile(file); string(got) != want {
			t.Errorf("%s: %s, the document is %q, want %q", args, out, got, want)
		}
		if failed := strings.Contains(out, `"isError":true`); failed != (want == before) {
			t.Errorf("%s: the answer is %s", args, out)
		}
	}
}
