package agent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"net/url"
	"strings"
)

// Preset is a model service the settings offer by name, its address
// filled in. The user still chooses the model, as services rename theirs
// often.
type Preset struct {
	ID, Name string
	BaseURL  string
	// Local services need no API key.
	Local bool
	// Example is a model name to show as the field's placeholder.
	Example string
}

// Presets lists the built-in services followed by Custom for other API roots.
var Presets = []Preset{
	{ID: "openai", Name: "OpenAI", BaseURL: "https://api.openai.com/v1"},
	{ID: "deepseek", Name: "DeepSeek", BaseURL: "https://api.deepseek.com", Example: "deepseek-v4-pro"},
	{ID: "openrouter", Name: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1"},
	{ID: "opencode-go", Name: "OpenCode Go", BaseURL: "https://opencode.ai/inference/go/openai/v1"},
	{ID: "ollama", Name: "Ollama", BaseURL: "http://localhost:11434/v1", Local: true},
	{ID: "anthropic", Name: "Anthropic", BaseURL: "https://api.anthropic.com/v1", Example: "claude-opus-5-5"},
	{ID: Custom, Name: "自定义"},
}

// Custom is the preset of a service the user gives the address of.
const Custom = "custom"

// PresetOf is the preset with the ID, Custom's when there is none.
func PresetOf(id string) Preset {
	for _, p := range Presets {
		if p.ID == id {
			return p
		}
	}
	return Presets[len(Presets)-1]
}

// Settings are what is needed to ask a model.
type Settings struct {
	BaseURL, Model, APIKey string
	Protocol               string
	// Session is the conversation's ID for services that route by it
	// (OpenCode); empty gives each provider made its own.
	Session string
}

// NewSessionID is a new conversation ID, in OpenCode's "ses_" form.
func NewSessionID() string {
	var b [16]byte
	rand.Read(b[:])
	return "ses_" + hex.EncodeToString(b[:])
}

// isOpenCode reports OpenCode's gateway, which requires a session ID on
// every conversation request.
func isOpenCode(u *url.URL) bool {
	host := strings.ToLower(u.Hostname())
	return host == "opencode.ai" || strings.HasSuffix(host, ".opencode.ai")
}

// Errors of settings that cannot be used.
var (
	ErrNoModel    = errors.New("no model is set")
	ErrNoKey      = errors.New("no API key is set")
	ErrBadAddress = errors.New("the address must start with https:// (http:// only for this computer)")
)

// IsLocal reports an address on this computer, which may use plain http
// and needs no key.
func IsLocal(base string) bool {
	u, err := url.Parse(strings.TrimSpace(base))
	if err != nil {
		return false
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Check reports why the settings cannot be used, or nil. Documents go to
// the service, so only https leaves this computer.
func (s Settings) Check() error {
	if err := s.CheckService(); err != nil {
		return err
	}
	if strings.TrimSpace(s.Model) == "" {
		return ErrNoModel
	}
	return nil
}

// CheckService reports why the service cannot be reached with the settings,
// whatever the model: enough to list its models.
func (s Settings) CheckService() error {
	u, err := url.Parse(strings.TrimSpace(s.BaseURL))
	if err != nil || u.Host == "" || (u.Scheme != "https" && !(u.Scheme == "http" && IsLocal(s.BaseURL))) {
		return ErrBadAddress
	}
	if strings.TrimSpace(s.APIKey) == "" && !IsLocal(s.BaseURL) {
		return ErrNoKey
	}
	return nil
}

// An empty protocol is automatic, including for preferences saved before the picker.
const (
	ProtocolChat      = "chat-completions"
	ProtocolResponses = "responses"
	ProtocolAnthropic = "anthropic"
)

func responsesReasoner(model string) bool {
	switch strings.TrimPrefix(strings.ToLower(strings.TrimSpace(model)), "openai/") {
	case "gpt-6.2-sol", "gpt-6.2-astra":
		return true
	}
	return false
}

func isAnthropicHost(u *url.URL) bool {
	if u == nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "api.anthropic.com" || strings.HasSuffix(host, ".anthropic.com")
}

func (s Settings) EffectiveProtocol() string {
	switch s.Protocol {
	case ProtocolChat, ProtocolResponses, ProtocolAnthropic:
		return s.Protocol
	}
	u, err := url.Parse(strings.TrimSpace(s.BaseURL))
	if err == nil && u.Scheme == "https" {
		if isAnthropicHost(u) {
			return ProtocolAnthropic
		}
		if isOpenCode(u) {
			p := strings.TrimRight(u.Path, "/")
			if strings.HasSuffix(p, "/anthropic") || strings.Contains(p, "/anthropic/") {
				return ProtocolAnthropic
			}
		}
		if responsesReasoner(s.Model) && (strings.EqualFold(u.Hostname(), "api.openai.com") || strings.EqualFold(u.Hostname(), "openrouter.ai")) {
			return ProtocolResponses
		}
	}
	return ProtocolChat
}

// openCodeBase returns the API root OpenCode Go serves for protocol. OpenCode
// exposes its OpenAI and Anthropic APIs on separate paths under the same
// gateway, and the other protocol's path answers 404 with no message. The
// documented base without an API path is completed here as well.
func openCodeBase(raw, protocol string) string {
	trimmed := strings.TrimSpace(raw)
	u, err := url.Parse(trimmed)
	if err != nil || !isOpenCode(u) {
		return trimmed
	}
	p := strings.TrimRight(u.Path, "/")
	isPath := func(prefix string) bool {
		return p == prefix || strings.HasPrefix(p, prefix+"/")
	}
	switch {
	case p == "/inference/go" || p == "/inference/go/v1" || isPath("/inference/go/openai") || isPath("/inference/go/anthropic"):
		suffix := "/openai/v1"
		if protocol == ProtocolAnthropic {
			suffix = "/anthropic/v1"
		}
		u.Path = "/inference/go" + suffix
		return u.String()
	case p == "/zen/go" || p == "/zen/go/v1":
		u.Path = "/zen/go/v1"
		return u.String()
	}
	return trimmed
}

type ModelService interface {
	Provider
	Models(context.Context) ([]string, error)
}

func (s Settings) Provider() ModelService {
	protocol := s.EffectiveProtocol()
	baseURL := openCodeBase(s.BaseURL, protocol)
	model := strings.TrimSpace(s.Model)
	key := strings.TrimSpace(s.APIKey)
	u, _ := url.Parse(baseURL)
	session := ""
	if u != nil && isOpenCode(u) {
		session = s.Session
		if session == "" {
			session = NewSessionID()
		}
	}
	if protocol == ProtocolAnthropic {
		return &Anthropic{BaseURL: baseURL, Model: model, APIKey: key, Session: session}
	}
	chat := ChatCompletions{
		BaseURL:         baseURL,
		Model:           model,
		APIKey:          key,
		Session:         session,
		ReplayReasoning: u != nil && strings.HasSuffix(u.Hostname(), ".deepseek.com"),
	}
	if protocol == ProtocolResponses {
		return &Responses{chat}
	}
	return &chat
}
