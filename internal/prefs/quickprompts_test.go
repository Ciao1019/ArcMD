package prefs

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestQuickPromptsPrefsRoundTrip(t *testing.T) {
	s := Store{Path: filepath.Join(t.TempDir(), "prefs.json")}
	if err := os.WriteFile(s.Path, []byte(`{"version":1,"ai":{"model":"legacy-model","writePolicy":"auto"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := s.Load()
	if err != nil || p.AI.Model != "legacy-model" || p.AI.EffectiveWritePolicy() != AIWriteAuto || p.AI.HasCustomQuickPrompts() {
		t.Fatalf("legacy prefs did not load cleanly: err=%v ai=%+v", err, p.AI)
	}
	if got := p.AI.EffectiveQuickPrompts(); !slices.Equal(got, DefaultQuickPrompts()) {
		t.Fatalf("legacy effective quick prompts = %+v; want defaults", got)
	}

	// Built-ins can be renamed, customized, or deleted; invalid fields/items are cleaned.
	p.AI.SetQuickPrompts([]QuickPrompt{
		{ID: "polish", Name: " 精简润色 ", Prompt: " Keep the tone.\nKeep structure. "},
		{ID: "translate", Name: "Bad\nName", Prompt: strings.Repeat("字", MaxQuickPromptText+1)},
		{ID: "custom-Abc", Name: " Short summary ", Prompt: " Three points: {{target}} "},
		{ID: "custom-Abc", Name: "Duplicate", Prompt: "Ignore"},
		{ID: "ask", Name: "Unknown builtin", Prompt: "Ignore"},
		{ID: "custom-empty", Name: "Empty prompt", Prompt: "  "},
		{ID: "custom-bad", Name: "New\nline", Prompt: "Ignore"},
	})
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	p, err = s.Load()
	if err != nil {
		t.Fatal(err)
	}
	want := []QuickPrompt{
		{ID: "polish", Name: "精简润色", Prompt: "Keep the tone.\nKeep structure."},
		{ID: "translate"},
		{ID: "custom-Abc", Name: "Short summary", Prompt: "Three points: {{target}}"},
	}
	if p.AI.Model != "legacy-model" || p.AI.EffectiveWritePolicy() != AIWriteAuto || !p.AI.HasCustomQuickPrompts() {
		t.Fatalf("round trip metadata changed: %+v", p.AI)
	}
	if got := p.AI.EffectiveQuickPrompts(); !slices.Equal(got, want) {
		t.Fatalf("round trip = %+v; want %+v", got, want)
	}

	// Explicit empty list persists across reload without resurrecting defaults.
	p.AI.SetQuickPrompts(nil)
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(s.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"quickPrompts": []`) {
		t.Fatalf("expected explicit empty quickPrompts in JSON, got:\n%s", raw)
	}
	p, err = s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !p.AI.HasCustomQuickPrompts() || len(p.AI.EffectiveQuickPrompts()) != 0 {
		t.Fatalf("empty quick prompts did not survive reload: hasCustom=%v items=%+v", p.AI.HasCustomQuickPrompts(), p.AI.EffectiveQuickPrompts())
	}

	// Restoring defaults collapses back to nil and omits quickPrompts from JSON.
	p.AI.SetQuickPrompts(DefaultQuickPrompts())
	if p.AI.HasCustomQuickPrompts() || p.AI.QuickPrompts != nil {
		t.Fatalf("default list should normalize to nil: %+v", p.AI.QuickPrompts)
	}
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(s.Path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "quickPrompts") {
		t.Fatalf("default quick prompts should be omitted from JSON, got:\n%s", raw)
	}
}
