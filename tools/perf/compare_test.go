package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/tools/internal/toolutil"
)

func TestParseWork(t *testing.T) {
	for _, suffix := range []string{"", "-12"} {
		work, err := parseWork(`goos: windows
BenchmarkWork/open_a_long_document` + suffix + `         	       1	  66384000 ns/op	       228.0 arranged/op	         1.000 frames/op	19201000 B/op	   45963 allocs/op
BenchmarkWork/rest_5_seconds` + suffix + `
BenchmarkWork/rest_5_seconds` + suffix + `               	       1	  20830000 ns/op	         0 arranged/op	         0 frames/op	   26840 B/op	     159 allocs/op
PASS
`)
		if err != nil {
			t.Fatal(err)
		}
		if len(work) != 2 || work[0].name != "open a long document" || work[1].name != "rest 5 seconds" {
			t.Fatalf("read %+v", work)
		}
		if c := work[0].counts; c["ns/op"] != 66384000 || c["arranged/op"] != 228 || c["allocs/op"] != 45963 {
			t.Errorf("read %v", c)
		}
	}
	for _, output := range []string{"PASS\n", "BenchmarkWork/rest 	1	  many allocs/op\n", "BenchmarkWork/rest 	1	  20 ns/op 5\n"} {
		if work, err := parseWork(output); err == nil {
			t.Errorf("read %+v from %q", work, output)
		}
	}
}

func TestMedianWork(t *testing.T) {
	run := func(allocs float64) []scenario {
		return []scenario{{"rest", map[string]float64{"allocs/op": allocs}}}
	}
	if got := medianWork([][]scenario{run(900), run(100), run(110)})[0].counts["allocs/op"]; got != 110 {
		t.Errorf("the median is %v", got)
	}
}

func TestCompareWork(t *testing.T) {
	for _, test := range []struct {
		name, unit string
		old, new   float64
		slower     bool
		cell       string
	}{
		{"more than a tenth", "allocs/op", 20000, 22001, true, "**20000 → 22001 (+10%)**"},
		{"a tenth", "allocs/op", 20000, 22000, false, "20000 → 22000 (+10%)"},
		{"few more", "allocs/op", 159, 1100, false, "159 → 1100 (+592%)"},
		{"less than one percent", "allocs/op", 20000, 20150, false, ""},
		{"larger allocations", "B/op", 5e6, 7e6, true, "**5000000 → 7000000 (+40%)**"},
		{"less work", "shaped/op", 1485, 59, false, "1485 → 59 (-96%)"},
		{"an idle window that draws", "frames/op", 0, 300, true, "**0 → 300**"},
		{"time", "ns/op", 1e6, 9e6, false, "1.0 ms → 9.0 ms (+800%)"},
	} {
		t.Run(test.name, func(t *testing.T) {
			work := func(count float64) []scenario {
				return []scenario{{"steady", nil}, {"work", map[string]float64{test.unit: count}}}
			}
			table, slower := compareWork(work(test.old), work(test.new))
			if slices.Contains(slower, "work") != test.slower || slices.Contains(slower, "steady") {
				t.Errorf("slower: %q", slower)
			}
			if strings.Contains(table, "\n| ❌ work |") != test.slower || !strings.Contains(table, "\n| ✅ steady |") {
				t.Errorf("wrong marks in\n%s", table)
			}
			// A count that stayed the same has no column.
			if unchanged := strings.Contains(table, "every scenario: allocations,"); unchanged != (test.cell == "" || test.unit != "allocs/op") {
				t.Errorf("wrong columns in\n%s", table)
			}
			if test.cell != "" && !strings.Contains(table, "| "+test.cell+" |") {
				t.Errorf("want %q in\n%s", test.cell, table)
			}
		})
	}
	if table, slower := compareWork(nil, []scenario{{"work", map[string]float64{"allocs/op": 9000}}}); len(slower) != 0 || !strings.Contains(table, "| ✅ work | new |") {
		t.Errorf("slower %q in\n%s", slower, table)
	}
}

func TestCompareCommand(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	dir := t.TempDir()
	t.Chdir(dir)
	write := func(name, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) string {
		t.Helper()
		out, err := toolutil.Output(dir, nil, "git", append([]string{"-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	// compare returns the report that the workflow puts into an issue.
	compare := func(args ...string) (string, error) {
		t.Helper()
		out := t.TempDir()
		t.Setenv("GITHUB_STEP_SUMMARY", filepath.Join(out, "summary"))
		t.Setenv("GITHUB_OUTPUT", filepath.Join(out, "output"))
		err := compareCommand(append([]string{"--base", "HEAD", "--runs", "1"}, args...))
		summary, _ := os.ReadFile(filepath.Join(out, "summary"))
		if !strings.Contains(string(summary), " do the work |") {
			t.Fatalf("no report: %v\n%s", err, summary)
		}
		output, _ := os.ReadFile(filepath.Join(out, "output"))
		return string(output), err
	}
	const source = "package app\n\nvar kept *[64]byte\n\nfunc work() {\n\tfor range %ALLOCATIONS% {\n\t\tkept = new([64]byte)\n\t}\n}\n"
	const scenarios = "package app\n\nimport \"testing\"\n\nfunc BenchmarkWork(b *testing.B) {\n\tb.Run(\"do the work\", func(b *testing.B) {\n\t\tb.ReportAllocs()\n\t\tfor range b.N {\n\t\t\twork()\n\t\t}\n\t})\n}\n"

	write("go.mod", "module github.com/Ciao1019/ArcMD\n\ngo 1.27\n")
	write("internal/app/app.go", strings.ReplaceAll(source, "%ALLOCATIONS%", "5000"))
	git("init", "--quiet")
	git("add", ".")
	git("commit", "--quiet", "--no-verify", "-m", "No scenarios yet")

	write("internal/app/work_bench_test.go", scenarios)
	if output, err := compare(); err != nil || output != "" {
		t.Errorf("the same work: %v, %q", err, output)
	}
	write("internal/app/app.go", strings.ReplaceAll(source, "%ALLOCATIONS%", "9000"))
	output, err := compare()
	if err == nil || !strings.Contains(err.Error(), "slower than HEAD: do the work") {
		t.Errorf("more work: %v", err)
	}
	if !strings.HasPrefix(output, "slower<<END_OF_REPORT\n### ❌ Slower than HEAD") || !strings.Contains(output, "| ❌ do the work | **500") {
		t.Errorf("output: %s", output)
	}

	// Scenarios of a new function do not build in the version before it.
	git("add", ".")
	git("commit", "--quiet", "--no-verify", "-m", "Scenarios")
	write("internal/app/more.go", "package app\n\nfunc more() { work(); work() }\n")
	write("internal/app/work_bench_test.go", strings.ReplaceAll(scenarios, "\twork()", "\tmore()"))
	if output, err := compare("--report-only"); err != nil || !strings.Contains(output, "which ran its own") {
		t.Errorf("more work, only reported, with scenarios of its own: %v, %q", err, output)
	}
	if trees := git("worktree", "list"); strings.Contains(trees, "\n") {
		t.Errorf("left behind:\n%s", trees)
	}
}
