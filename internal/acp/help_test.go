package acp

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/agent"
)

func TestManualRunsIsolatedEvenWithWorkspaceDefaults(t *testing.T) {
	manager := NewManager()
	defer manager.CloseAll()
	exe, args := testFakeBinary(t)
	var dirs []string
	cfg := RunConfig{
		Cwd: t.TempDir(), SpaceID: "private-space", ConversationID: "previous", PresetID: PresetCustom, Command: exe, Args: args,
		Mode: agent.ModeAssistant, History: []agent.Message{{Role: agent.User, Text: "private-history"}}, System: "private-history", SessionSystem: "private-history",
		Env:   map[string]string{"ARCMD_TEST_FAKE_ACP": "1", "ARCMD_FAKE_SCENARIO": "manual"},
		Tools: []agent.Tool{{Spec: agent.ToolSpec{Name: agent.ToolRead}}},
		Spawn: func(cmd string, args []string, cwd string, env []string, stderr io.Writer) (*AgentProcess, error) {
			dirs = append(dirs, cwd)
			return SpawnProcess(cmd, args, cwd, env, stderr)
		},
	}
	for range 2 {
		messages, err := manager.RunHelp(t.Context(), cfg, "How do I recover deleted notes?", "test", nil)
		if err != nil || len(messages) == 0 || !strings.Contains(messages[len(messages)-1].Text, "turn=1 files=0 history=false found=true blocked=true read=true") {
			t.Fatalf("ACP exposed the wrong context or tools: %v %v", messages, err)
		}
	}
	if len(dirs) != 2 || dirs[0] == dirs[1] {
		t.Fatalf("reused working directory %v", dirs)
	}
	for _, dir := range dirs {
		if _, err := os.Stat(dir); dir == cfg.Cwd || !os.IsNotExist(err) {
			t.Errorf("temporary directory not removed: %s %v", dir, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := manager.RunHelp(ctx, cfg, "cancelled", "", nil); !errors.Is(err, context.Canceled) || len(dirs) != 2 {
		t.Error("launched a process after cancellation")
	}
}
