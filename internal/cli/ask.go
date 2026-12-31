package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/Ciao1019/ArcMD/internal/acp"
	"github.com/Ciao1019/ArcMD/internal/agent"
	"github.com/Ciao1019/ArcMD/internal/agentmcp"
	"github.com/Ciao1019/ArcMD/internal/app"
	"github.com/Ciao1019/ArcMD/internal/help"
	"github.com/Ciao1019/ArcMD/internal/prefs"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/spacefs"
)

const askUsage = `usage: arcmd ask [flags] "question"

Ask about your space or how to use ArcMD. Prefix a question with /help to
use only the manual or /space to use the space. The terminal shows tool
calls and checks citations. Use -local-help to read the manual offline
without opening a space, loading credentials or contacting an agent.

The model or ACP agent is the one set in Settings › AI, or given by flags;
API keys come from ARCMD_AI_KEY (or local credentials configured in Settings).
ACP exposes read-only ArcMD tools. Use a trusted agent, as its own local
permissions still apply and npx may download a missing adapter.

`

func acpSecretName(presetID string) string {
	presetID = strings.TrimSpace(presetID)
	if presetID == "" {
		presetID = acp.PresetClaudeCode
	}
	return "acp-api-key-" + presetID
}

// ask runs "arcmd ask"; it returns the process's exit code.
func ask(args []string, cfg app.Config, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("ask", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, askUsage); fs.PrintDefaults() }
	localHelp := fs.Bool("local-help", false, "look up a question in the bundled manual offline")
	spaceArg := fs.String("space", "", "space name, ID or folder (default: the active space)")
	backendFlag := fs.String("backend", os.Getenv("ARCMD_AI_BACKEND"), "AI backend: api or acp (default: settings)")
	acpTarget := fs.String("acp", os.Getenv("ARCMD_AI_ACP"), "ACP preset ID (e.g. claude-code-acp, codex-acp, gemini-acp) or command path")
	acpArgsFlag := fs.String("acp-args", "", "optional arguments for the ACP command")
	effortFlag := fs.String("effort", os.Getenv("ARCMD_AI_EFFORT"), "ACP thinking depth: off, low, medium, high, xhigh, max (default: settings)")
	base := fs.String("base-url", os.Getenv("ARCMD_AI_BASE_URL"), "model service API root (default: settings)")
	model := fs.String("model", os.Getenv("ARCMD_AI_MODEL"), "model name (default: settings)")
	protocol := fs.String("protocol", os.Getenv("ARCMD_AI_PROTOCOL"), "API protocol: auto, chat-completions, responses or anthropic (default: settings)")
	steps := fs.Int("max-steps", agent.DefaultMaxSteps, "most model steps for the question")
	verbose := fs.Bool("v", false, "print each tool's whole result")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	rawQuestion := strings.Join(fs.Args(), " ")
	_, _, explicitScope := help.Override(rawQuestion)
	question, only := help.Question(rawQuestion, "")
	if question == "" {
		fs.Usage()
		return 2
	}
	if *localHelp {
		return printLocalHelp(question, stdout, stderr)
	}
	if strings.TrimSpace(*spaceArg) != "" && !explicitScope {
		only = false
	}
	p, err := prefs.Store{Path: filepath.Join(cfg.ConfigDir, "prefs.json")}.Load()
	if err != nil {
		if only {
			return printLocalHelp(question, stdout, stderr)
		}
		fmt.Fprintln(stderr, "arcmd:", err)
		return 1
	}

	backend := p.AI.EffectiveBackend()
	if strings.TrimSpace(*acpTarget) != "" && strings.TrimSpace(*backendFlag) == "" {
		backend = prefs.AIBackendACP
	}
	if b := strings.ToLower(strings.TrimSpace(*backendFlag)); b != "" {
		switch b {
		case prefs.AIBackendAPI, prefs.AIBackendACP:
			backend = b
		default:
			fmt.Fprintf(stderr, "arcmd: unknown backend %q (use api or acp)\n", *backendFlag)
			return 2
		}
	}

	if backend == prefs.AIBackendACP {
		return askViaACP(cfg, p.AI, *spaceArg, *acpTarget, *acpArgsFlag, *model, *effortFlag, *verbose, only, question, stdout, stderr)
	}

	settings := agent.Settings{BaseURL: *base, Model: *model, APIKey: os.Getenv("ARCMD_AI_KEY"), Protocol: p.AI.Protocol}
	switch choice := strings.ToLower(strings.TrimSpace(*protocol)); choice {
	case "":
	case "auto":
		settings.Protocol = ""
	case agent.ProtocolChat, agent.ProtocolResponses, agent.ProtocolAnthropic:
		settings.Protocol = choice
	default:
		fmt.Fprintf(stderr, "arcmd: unknown protocol %q (use auto, chat-completions, responses or anthropic)\n", *protocol)
		return 2
	}
	if settings.BaseURL == "" {
		settings.BaseURL = p.AI.BaseURL
		if settings.BaseURL == "" {
			settings.BaseURL = agent.PresetOf(p.AI.Provider).BaseURL
		}
	}
	if settings.Model == "" {
		settings.Model = p.AI.Model
	}
	if err := settings.Check(); err != nil {
		if only {
			return printLocalHelp(question, stdout, stderr)
		}
		fmt.Fprintln(stderr, "arcmd: cannot ask:", err, "(set them in Settings › AI, or with -base-url, -model and ARCMD_AI_KEY)")
		return 1
	}
	src, err := prepareAsk(cfg, *spaceArg, question, only)
	if err != nil {
		fmt.Fprintln(stderr, "arcmd:", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ag := &agent.Agent{
		Provider: settings.Provider(),
		System:   src.system,
		Tools:    src.tools,
		MaxSteps: *steps,
		Retries:  2,
	}
	fmt.Fprintf(stderr, "%s, model %s\n\n", src.label, settings.Model)
	return runAndVerifyAsk(ctx, src.view, question, *verbose, stdout, stderr, func(emit func(agent.Event)) ([]agent.Message, error) {
		return ag.Run(ctx, []agent.Message{{Role: agent.User, Text: question}}, emit)
	})
}

// acpTargetSettings keeps overrides local to the selected preset or custom
// executable. Explicit model and effort flags are applied afterwards.
func acpTargetSettings(aiPrefs prefs.AI, acpFlag, acpArgsFlag string) prefs.AI {
	presetID := aiPrefs.ACPPreset
	command := aiPrefs.ACPCommand
	cmdArgs := append([]string(nil), aiPrefs.ACPArgs...)

	if target := strings.TrimSpace(acpFlag); target != "" {
		matched := false
		for _, pr := range acp.Presets {
			if pr.ID != acp.PresetCustom && (pr.ID == target || pr.Command == target) {
				presetID = pr.ID
				command = ""
				cmdArgs = nil
				matched = true
				break
			}
		}
		if !matched {
			presetID = acp.PresetCustom
			command = target
			cmdArgs = nil
		}
	}
	if presetID == "" {
		presetID = acp.PresetClaudeCode
	}
	if strings.TrimSpace(acpArgsFlag) != "" {
		cmdArgs = strings.Fields(acpArgsFlag)
	}
	if presetID != acp.PresetOf(aiPrefs.ACPPreset).ID || command != aiPrefs.ACPCommand {
		aiPrefs.ACPEnv = nil
		aiPrefs.ACPAuthMethod = ""
		aiPrefs.ACPModel = ""
		aiPrefs.ACPEffort = ""
	}
	aiPrefs.ACPPreset, aiPrefs.ACPCommand, aiPrefs.ACPArgs = presetID, command, cmdArgs
	return aiPrefs
}

func askViaACP(
	cfg app.Config,
	aiPrefs prefs.AI,
	spaceArg, acpFlag, acpArgsFlag, modelFlag, effortFlag string,
	verbose, only bool,
	question string,
	stdout, stderr io.Writer,
) int {
	aiPrefs = acpTargetSettings(aiPrefs, acpFlag, acpArgsFlag)
	presetID, command, cmdArgs := aiPrefs.ACPPreset, aiPrefs.ACPCommand, aiPrefs.ACPArgs
	if presetID == acp.PresetCustom && strings.TrimSpace(command) == "" {
		if only {
			return printLocalHelp(question, stdout, stderr)
		}
		fmt.Fprintln(stderr, "arcmd: cannot ask via ACP: no ACP command is set (configure Settings › AI or pass -acp)")
		return 1
	}

	src, err := prepareAsk(cfg, spaceArg, question, only)
	if err != nil {
		fmt.Fprintln(stderr, "arcmd:", err)
		return 1
	}

	modelName := strings.TrimSpace(modelFlag)
	if modelName == "" {
		modelName = aiPrefs.ACPModel
	}
	effort := strings.TrimSpace(effortFlag)
	if effort == "" {
		effort = aiPrefs.ACPEffort
	}
	apiKey := os.Getenv("ARCMD_AI_KEY")
	if apiKey == "" && cfg.ConfigDir != "" {
		secrets := prefs.Secrets{Dir: filepath.Join(cfg.ConfigDir, "credentials")}
		if b, serr := secrets.Get(acpSecretName(presetID)); serr == nil {
			apiKey = string(b)
		}
	}

	label := acp.PresetOf(presetID).Name
	if presetID == acp.PresetCustom && command != "" {
		label = command
	}
	if modelName != "" {
		label += " (" + modelName + ")"
	}
	fmt.Fprintf(stderr, "%s, ACP %s\n\n", src.label, label)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	mgr := acp.NewManager()
	defer mgr.CloseAll()

	return runAndVerifyAsk(ctx, src.view, question, verbose, stdout, stderr, func(emit func(agent.Event)) ([]agent.Message, error) {
		run := acp.RunConfig{
			PresetID:   presetID,
			Command:    command,
			Args:       cmdArgs,
			AuthMethod: aiPrefs.ACPAuthMethod,
			APIKey:     apiKey,
			Env:        aiPrefs.ACPEnv,
			Model:      modelName,
			Effort:     effort,
			MCPCommand: agentmcp.ResolveSessionBinary(),
		}
		if only {
			return mgr.RunHelp(ctx, run, question, app.Version, emit)
		}
		run.SpaceID, run.ConversationID, run.Cwd = src.space.ID, "cli-ask", src.space.Root
		run.Mode, run.System, run.Tools = agent.ModeAsk, src.system, src.tools
		run.History = []agent.Message{{Role: agent.User, Text: question}}
		return mgr.Run(ctx, run, emit)
	})
}

func printLocalHelp(question string, stdout, stderr io.Writer) int {
	fmt.Fprintln(stderr, "ArcMD Help (offline)")
	fmt.Fprintln(stdout, agent.LocalHelp(question))
	return 0
}

type askSource struct {
	label, system string
	tools         []agent.Tool
	space         *space.Space
	view          *spacefs.FS
}

// Product questions are resolved before looking up a space or reading an
// overview. In particular, a missing or invalid -space cannot affect them.
func prepareAsk(cfg app.Config, spaceArg, question string, only bool) (askSource, error) {
	if only {
		return askSource{label: "ArcMD Help", system: agent.HelpPrompt(question, app.Version), tools: agent.HelpTools()}, nil
	}
	sp, err := findSpace(cfg, spaceArg)
	if err != nil {
		return askSource{}, err
	}
	view := buildSpaceFS(sp)
	overview, err := view.Overview(6000)
	if err != nil {
		return askSource{}, fmt.Errorf("cannot read the space: %w", err)
	}
	return askSource{
		label:  fmt.Sprintf("space %q (%s)", sp.Name, sp.Root),
		system: agent.Prompt(agent.Context{Space: sp.Name, Overview: overview, Now: time.Now()}),
		tools:  agent.SpaceTools(view), space: sp, view: view,
	}, nil
}

func buildSpaceFS(sp *space.Space) *spacefs.FS {
	view := spacefs.New(sp.Root, app.QAPage)
	if sp.IsExternal() {
		files := sp.ExternalFiles
		if files == nil {
			files = map[string]string{}
		}
		view.SetFiles(files)
	}
	return view
}

func runAndVerifyAsk(
	ctx context.Context,
	view *spacefs.FS,
	question string,
	verbose bool,
	stdout, stderr io.Writer,
	runFn func(emit func(agent.Event)) ([]agent.Message, error),
) int {
	started := time.Now()
	var answer strings.Builder
	var input, output int
	added, err := runFn(func(e agent.Event) {
		switch e.Kind {
		case agent.TextDelta:
			answer.WriteString(e.Text)
			fmt.Fprint(stdout, e.Text)
		case agent.StepDone:
			input += e.Usage.Input
			output += e.Usage.Output
			if len(e.Message.Calls) > 0 && answer.Len() > 0 {
				fmt.Fprintln(stdout)
				answer.Reset()
			}
		case agent.ToolStart:
			fmt.Fprintf(stderr, "→ %s %s\n", e.Call.Name, e.Call.Args)
		case agent.ToolDone:
			result := e.Result
			if !verbose {
				result, _, _ = strings.Cut(result, "\n")
			}
			fmt.Fprintf(stderr, "  ← %s\n", strings.ReplaceAll(result, "\n", "\n    "))
		case agent.Retrying:
			fmt.Fprintln(stderr, "  (retrying:", e.Text+")")
		}
	})
	fmt.Fprintln(stdout)
	if view == nil && ctx.Err() == nil && (err != nil || strings.TrimSpace(answer.String()) == "") {
		if err != nil {
			fmt.Fprintln(stderr, "arcmd:", err)
		}
		return printLocalHelp(question, stdout, stderr)
	}
	if err != nil {
		fmt.Fprintln(stderr, "arcmd:", err)
		return 1
	}
	final := ""
	if n := len(added); n > 0 {
		final = added[n-1].Text
	}
	calls, modelSteps := 0, 0
	for _, m := range added {
		if m.Role == agent.Assistant {
			modelSteps++
			calls += len(m.Calls)
		}
	}
	fmt.Fprintf(stderr, "\n%d tool calls, %d model steps, %s", calls, modelSteps, time.Since(started).Round(100*time.Millisecond))
	if input+output > 0 {
		fmt.Fprintf(stderr, ", %d tokens in, %d out", input, output)
	}
	fmt.Fprintln(stderr)
	bad := 0
	for _, c := range agent.Citations(final) {
		if strings.HasPrefix(c.Path, help.Prefix) || view == nil {
			if a := help.Lookup(c.Path); !a.Range(c.From, c.To) {
				fmt.Fprintf(stderr, "✗ [%s#L%d-L%d] invalid help citation\n", c.Path, c.From, c.To)
				bad++
			}
			continue
		}
		page, err := view.Page(c.Path)
		switch {
		case err != nil:
			fmt.Fprintf(stderr, "✗ [%s#L%d] %v\n", c.Path, c.From, err)
			bad++
		case c.From < 1 || c.To > len(page.Lines):
			fmt.Fprintf(stderr, "✗ [%s#L%d-L%d] past the document's %d lines\n", c.Path, c.From, c.To, len(page.Lines))
			bad++
		}
	}
	if bad > 0 {
		return 3
	}
	return 0
}

// findSpace is the space named by arg: a folder, a space's name or ID, or
// the active space when arg is empty.
func findSpace(cfg app.Config, arg string) (*space.Space, error) {
	if arg != "" {
		if info, err := os.Stat(arg); err == nil && info.IsDir() {
			abs, _ := filepath.Abs(arg)
			return &space.Space{Name: filepath.Base(abs), Root: abs}, nil
		}
	}
	st, err := space.NewStore(filepath.Join(cfg.ConfigDir, "spaces.json")).Load()
	if err != nil {
		return nil, err
	}
	if arg == "" {
		if sp := st.ActiveSpace(); sp != nil {
			return sp, nil
		}
		return nil, fmt.Errorf("there is no space yet; give a folder with -space")
	}
	for _, sp := range st.Spaces {
		if sp.ID == arg || strings.EqualFold(sp.Name, arg) {
			return sp, nil
		}
	}
	return nil, fmt.Errorf("no space named %q", arg)
}
