package acp

import (
	"context"
	"os"

	"github.com/Ciao1019/ArcMD/internal/agent"
)

// RunHelp uses a fresh conversation and an empty working directory. A warm
// workspace session may remember its old instructions and note contents even
// when the current MCP tool list has been replaced. The adapter is still a
// user-trusted local process, not an OS sandbox.
func (m *Manager) RunHelp(ctx context.Context, cfg RunConfig, question, version string, emit func(agent.Event)) ([]agent.Message, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "arcmd-help-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	cfg.Cwd = dir
	cfg.SpaceID = "arcmd-help"
	cfg.ConversationID = agent.NewSessionID()
	defer m.CloseConversation(cfg.SpaceID, cfg.ConversationID)
	cfg.Mode = agent.ModeAsk
	cfg.SessionSystem = "Use only the arcmd MCP search_help and read_help tools. Never inspect the filesystem or run commands."
	cfg.System = agent.HelpPrompt(question, version)
	cfg.History = []agent.Message{{Role: agent.User, Text: question}}
	cfg.Tools = agent.HelpTools()
	cfg.OnPermission = nil
	cfg.OnQuestion = nil
	return m.Run(ctx, cfg, emit)
}
