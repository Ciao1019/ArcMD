package main

import (
	"context"
	"flag"
	"fmt"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/Ciao1019/ArcMD/tools/internal/toolutil"
)

const (
	workDirectory = "internal/app"
	workFile      = "work_bench_test.go"
	workBenchmark = "BenchmarkWork"
)

// scenario is a part of BenchmarkWork and what it counted, by unit.
type scenario struct {
	name   string
	counts map[string]float64
}

// workCounts are the counts that decide whether a scenario is slower. A growth
// below least is too little to notice, however small the count was. How often
// bindings run is not one of them: they are cheap, and running more of them
// instead of making elements anew is how a view gets faster.
var workCounts = []struct {
	unit, label string
	least       float64
}{
	{"allocs/op", "Allocations", 1000},
	{"B/op", "Bytes allocated", 1e6},
	{"frames/op", "Frames", 5},
	{"made/op", "Elements made", 50},
	{"arranged/op", "Elements laid out", 50},
	{"shaped/op", "Texts shaped", 50},
	{"painted/op", "Elements painted", 50},
}

func compareCommand(args []string) error {
	flags := flag.NewFlagSet("compare", flag.ContinueOnError)
	base := flags.String("base", "", "branch, tag or commit to compare this checkout with")
	runs := flags.Int("runs", 3, "times to run each version")
	reportOnly := flags.Bool("report-only", false, "succeed even if this checkout is slower")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *base == "" || *runs < 1 {
		return fmt.Errorf("compare requires --base and at least one run")
	}
	root, err := toolutil.Root()
	if err != nil {
		return err
	}
	commit, err := toolutil.Output(root, nil, "git", "rev-parse", "--short", "--verify", *base+"^{commit}")
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	before, after, own, err := measureWork(ctx, root, commit, *runs)
	if err != nil {
		return err
	}
	note := ""
	if own {
		note = fmt.Sprintf(" The scenarios of this version do not build in %s, which ran its own.", *base)
	}
	table, slower := compareWork(before, after)
	system := map[string]string{"darwin": "macOS", "windows": "Windows", "linux": "Linux"}[runtime.GOOS]
	title := fmt.Sprintf("### ✅ No slower than %s on %s", *base, system)
	if len(slower) > 0 {
		title = fmt.Sprintf("### ❌ Slower than %s on %s", *base, system)
	}
	report := fmt.Sprintf(`%s

What each scenario of %s/%s does: %s (%s) → this version, median of %d runs. ❌ marks a count that grew by more than 10%% and enough to notice, and · one that stayed within 1%%. Times differ from run to run and are only for reference.%s

%s`, title, workDirectory, workFile, *base, commit, *runs, note, table)
	fmt.Print(report)
	// GitHub shows the summary on the page of the run. The workflow puts the
	// output into an issue.
	if err := appendFile(os.Getenv("GITHUB_STEP_SUMMARY"), report); err != nil {
		return err
	}
	if len(slower) == 0 {
		return nil
	}
	if err := appendFile(os.Getenv("GITHUB_OUTPUT"), "slower<<END_OF_REPORT\n"+report+"END_OF_REPORT\n"); err != nil {
		return err
	}
	if *reportOnly {
		return nil
	}
	return fmt.Errorf("slower than %s: %s", *base, strings.Join(slower, ", "))
}

// measureWork builds the scenarios in the base version and in this checkout,
// then runs them in turn, so that a busy machine slows both. The base version
// runs the scenarios of this checkout, or its own if those do not build there.
func measureWork(ctx context.Context, root, commit string, runs int) (before, after []scenario, own bool, err error) {
	temp, err := os.MkdirTemp("", "arcmd-compare-")
	if err != nil {
		return nil, nil, false, err
	}
	defer os.RemoveAll(temp)
	// The go command finds overlaid files by the real path of its directory.
	if temp, err = filepath.EvalSymlinks(temp); err != nil {
		return nil, nil, false, err
	}
	base := filepath.Join(temp, "base")
	if _, err := toolutil.Output(root, nil, "git", "worktree", "add", "--detach", base, commit); err != nil {
		return nil, nil, false, err
	}
	defer toolutil.Output(root, nil, "git", "worktree", "remove", "--force", base)

	env := toolutil.Env(os.Environ(), map[string]string{"CGO_ENABLED": "0"})
	build := func(tree, binary string, flags ...string) error {
		fmt.Fprintln(os.Stderr, "Building", tree)
		args := append([]string{"test", "-c", "-trimpath", "-o", binary}, flags...)
		return toolutil.Run(ctx, tree, env, os.Stderr, "go", append(args, "./"+workDirectory)...)
	}
	overlay := filepath.Join(temp, "overlay.json")
	if err := toolutil.WriteJSON(overlay, map[string]any{"Replace": map[string]string{
		filepath.Join(base, workDirectory, workFile): filepath.Join(root, workDirectory, workFile),
	}}); err != nil {
		return nil, nil, false, err
	}
	baseBinary, binary := filepath.Join(temp, "base.exe"), filepath.Join(temp, "head.exe")
	if err := build(base, baseBinary, "-overlay", overlay); err != nil {
		fmt.Fprintln(os.Stderr, "These scenarios do not build there. Trying the ones it has.")
		own = true
		if build(base, baseBinary) != nil {
			return nil, nil, false, err
		}
	}
	if err := build(root, binary); err != nil {
		return nil, nil, false, err
	}

	run := func(tree, binary string) ([]scenario, error) {
		var output strings.Builder
		if err := toolutil.Run(ctx, filepath.Join(tree, workDirectory), env, &output, binary, "-test.run", "^$", "-test.bench", "^"+workBenchmark+"$", "-test.benchtime", "1x"); err != nil {
			return nil, fmt.Errorf("%w\n%s", err, output.String())
		}
		return parseWork(output.String())
	}
	var befores, afters [][]scenario
	for i := range runs {
		fmt.Fprintf(os.Stderr, "Run %d of %d\n", i+1, runs)
		if before, err = run(base, baseBinary); err != nil {
			return nil, nil, false, err
		}
		if after, err = run(root, binary); err != nil {
			return nil, nil, false, err
		}
		befores, afters = append(befores, before), append(afters, after)
	}
	return medianWork(befores), medianWork(afters), own, nil
}

var workLine = regexp.MustCompile(`(?m)^` + workBenchmark + `/(\S+?)(?:-\d+)?\s+1\s+(.+)$`)

// parseWork reads the output of one run.
func parseWork(output string) ([]scenario, error) {
	var work []scenario
	for _, line := range workLine.FindAllStringSubmatch(output, -1) {
		s := scenario{strings.ReplaceAll(line[1], "_", " "), map[string]float64{}}
		for pair := range slices.Chunk(strings.Fields(line[2]), 2) {
			value, err := strconv.ParseFloat(pair[0], 64)
			if err != nil || len(pair) != 2 {
				return nil, fmt.Errorf("unexpected result: %s", line[0])
			}
			s.counts[pair[1]] = value
		}
		work = append(work, s)
	}
	if len(work) == 0 {
		return nil, fmt.Errorf("no results of %s in:\n%s", workBenchmark, output)
	}
	return work, nil
}

// medianWork takes the median of each count over the runs of one version.
func medianWork(runs [][]scenario) []scenario {
	work := slices.Clone(runs[0])
	for i, s := range work {
		work[i].counts = map[string]float64{}
		for unit := range s.counts {
			var values []float64
			for _, run := range runs {
				values = append(values, run[i].counts[unit])
			}
			work[i].counts[unit] = median(values)
		}
	}
	return work
}

// compareWork makes the table of the report and names the scenarios that are
// slower. The workflow finds them by the ❌ that their rows start with.
func compareWork(before, after []scenario) (table string, slower []string) {
	base := map[string]map[string]float64{}
	for _, s := range before {
		base[s.name] = s.counts
	}
	header, unchanged := "| Scenario |", []string{}
	marks, rows := slices.Repeat([]string{"✅"}, len(after)), make([]string, len(after))
	for _, count := range workCounts {
		cells := make([]string, len(after))
		for i, now := range after {
			new := now.counts[count.unit]
			old := new
			if counts, ok := base[now.name]; ok {
				old = counts[count.unit]
			}
			cells[i] = change(old, new, "%.0f")
			if new > old*1.1 && new-old >= count.least {
				marks[i], cells[i] = "❌", "**"+cells[i]+"**"
			}
		}
		if !slices.ContainsFunc(cells, func(cell string) bool { return cell != "·" }) {
			unchanged = append(unchanged, strings.ToLower(count.label))
			continue
		}
		header += " " + count.label + " |"
		for i, cell := range cells {
			rows[i] += " " + cell + " |"
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s Time |\n|%s\n", header, strings.Repeat("---|", strings.Count(header, "|")))
	for i, now := range after {
		time := "new"
		if old, ok := base[now.name]; ok {
			time = change(old["ns/op"]/1e6, now.counts["ns/op"]/1e6, "%.1f ms")
		}
		fmt.Fprintf(&b, "| %s %s |%s %s |\n", marks[i], now.name, rows[i], time)
		if marks[i] == "❌" {
			slower = append(slower, now.name)
		}
	}
	if len(unchanged) > 0 {
		fmt.Fprintf(&b, "\nWithin 1%% in every scenario: %s.\n", strings.Join(unchanged, ", "))
	}
	return b.String(), slower
}

func change(old, new float64, format string) string {
	switch {
	case math.Abs(new-old) <= old/100:
		return "·"
	case old == 0:
		return fmt.Sprintf(format+" → "+format, old, new)
	}
	return fmt.Sprintf(format+" → "+format+" (%+.0f%%)", old, new, (new/old-1)*100)
}

func appendFile(path, text string) error {
	if path == "" {
		return nil
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}
