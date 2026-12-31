package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/app"
)

func TestAskOfflineHelp(t *testing.T) {
	cfg := app.Config{ConfigDir: t.TempDir()}
	for _, key := range []string{"ARCMD_AI_BACKEND", "ARCMD_AI_MODEL", "ARCMD_AI_BASE_URL", "ARCMD_AI_ACP", "ARCMD_AI_KEY", "ARCMD_AI_PROTOCOL"} {
		t.Setenv(key, "")
	}
	for _, args := range [][]string{{"怎么恢复误删的笔记？"}, {"/help 回收站"}, {"-local-help", "误删"}, {"-local-help", "-space", "unknown", "误删"}, {"-space", "unknown", "/help 误删"}} {
		var out, errOut bytes.Buffer
		if code := ask(args, cfg, &out, &errOut); code != 0 || !strings.Contains(out.String(), "help://zh-Hans/recovery#L3-L5") || !strings.Contains(errOut.String(), "offline") {
			t.Errorf("ask %v = %d, %s %s", args, code, &out, &errOut)
		}
	}
	var out, errOut bytes.Buffer
	if code := ask([]string{"-space", "Work", "怎么恢复误删的笔记？"}, cfg, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "cannot ask") {
		t.Errorf("explicit -space bypassed into offline help: %d, %s %s", code, &out, &errOut)
	}
	out.Reset()
	errOut.Reset()
	if code := ask([]string{"/space 误删的笔记"}, cfg, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "cannot ask") {
		t.Errorf("forced space: %d, %s", code, &errOut)
	}
	if code := ask([]string{"/help"}, cfg, &out, &errOut); code != 2 {
		t.Errorf("missing topic returned %d", code)
	}
	// Even invalid backend preferences and a missing space cannot block
	// explicitly local lookups.
	if err := os.WriteFile(filepath.Join(cfg.ConfigDir, "prefs.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ARCMD_AI_BACKEND", "wrong")
	if code := ask([]string{"-local-help", "/help 如何新建数据库"}, cfg, &out, &errOut); code != 0 || !strings.Contains(out.String(), "/database#") {
		t.Errorf("offline with invalid preferences: %d, %s %s", code, &out, &errOut)
	}
}

func TestAskManualOnlyAndCitationVerification(t *testing.T) {
	cfg := app.Config{ConfigDir: t.TempDir()}
	for _, tc := range []struct {
		answer string
		code   int
	}{
		{"See [help://en/recovery#L3-L5]", 0},
		{"See [help://en/recovery#L5-L50]", 3},
		{"See [help://en/not-real#L5]", 3},
		{"See [private.md#L1]", 3},
		{"", 0},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Messages []struct{ Content string }
				Tools    []struct{ Function struct{ Name string } }
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if len(body.Messages) != 2 || strings.Contains(body.Messages[0].Content, "private-folder") ||
				!strings.Contains(body.Messages[0].Content, "help://") || body.Messages[1].Content != "recover deleted notes" ||
				len(body.Tools) != 2 || body.Tools[0].Function.Name != "search_help" || body.Tools[1].Function.Name != "read_help" {
				t.Errorf("unexpected help request: %v", body)
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(w, `data: {"choices":[{"delta":{"content":%q},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n", tc.answer)
		}))
		var out, errOut bytes.Buffer
		code := ask([]string{"-space", "private-folder", "-backend", "api", "-protocol", "chat-completions", "-base-url", srv.URL, "-model", "fake", "/help recover deleted notes"}, cfg, &out, &errOut)
		srv.Close()
		if code != tc.code || !strings.Contains(out.String(), tc.answer) || strings.Contains(errOut.String(), "private-folder") || tc.answer == "" && !strings.Contains(out.String(), "/recovery#") {
			t.Errorf("ask %q returned %d, %s %s", tc.answer, code, &out, &errOut)
		}
	}
}
