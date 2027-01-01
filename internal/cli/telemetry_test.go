package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/agentmcp"
	"github.com/Ciao1019/ArcMD/internal/app"
	"github.com/Ciao1019/ArcMD/internal/prefs"
)

func clearCLITelemetryEnv(t *testing.T) {
	t.Helper()
	t.Setenv("ARCMD_TELEMETRY", "")
	t.Setenv("DO_NOT_TRACK", "")
	t.Setenv("CI", "")
	t.Setenv("ARCMD_HOME", "")
	t.Setenv("ARCMD_TELEMETRY_URL", "")
}

func TestCLITelemetryStatusOffAndFirstRunNotice(t *testing.T) {
	clearCLITelemetryEnv(t)
	dir := t.TempDir()
	cfg := app.Config{
		ConfigDir:    filepath.Join(dir, "config"),
		DocumentsDir: filepath.Join(dir, "spaces"),
	}

	// First regular CLI invocation prints the one-time notice to stderr and records launch_cli.
	var out1, err1 bytes.Buffer
	code, handled := dispatchCLI([]string{"spaces"}, cfg, strings.NewReader(""), &out1, &err1)
	if !handled || code != 0 {
		t.Fatalf("first spaces failed: handled=%v code=%d stderr=%s", handled, code, err1.String())
	}
	if !strings.Contains(err1.String(), "arcmd telemetry off") {
		t.Fatalf("expected one-time CLI telemetry notice on stderr, got %q", err1.String())
	}

	// Second regular CLI invocation must NOT repeat the notice.
	var out2, err2 bytes.Buffer
	code, handled = dispatchCLI([]string{"spaces"}, cfg, strings.NewReader(""), &out2, &err2)
	if !handled || code != 0 {
		t.Fatalf("second spaces failed: handled=%v code=%d stderr=%s", handled, code, err2.String())
	}
	if strings.Contains(err2.String(), "arcmd telemetry off") {
		t.Fatalf("expected CLI telemetry notice only once, got again: %q", err2.String())
	}

	// `arcmd telemetry status --json` reflects usage enabled and CLI launch recorded.
	var stOut, stErr bytes.Buffer
	code, handled = dispatchCLI([]string{"telemetry", "status", "--json"}, cfg, strings.NewReader(""), &stOut, &stErr)
	if !handled || code != 0 {
		t.Fatalf("telemetry status failed: code=%d stderr=%s", code, stErr.String())
	}
	var stResp struct {
		Status struct {
			UsageEnabled     bool   `json:"usage_enabled"`
			CrashEnabled     bool   `json:"crash_enabled"`
			AutoCheckEnabled bool   `json:"auto_check_enabled"`
			PreviewJSON      string `json:"preview_json"`
		} `json:"status"`
	}
	if err := json.Unmarshal(stOut.Bytes(), &stResp); err != nil {
		t.Fatalf("unmarshal status JSON: %v\n%s", err, stOut.String())
	}
	if !stResp.Status.UsageEnabled || !stResp.Status.CrashEnabled || !stResp.Status.AutoCheckEnabled {
		t.Fatalf("expected all telemetry toggles enabled initially: %+v", stResp.Status)
	}
	if !strings.Contains(stResp.Status.PreviewJSON, `"cli"`) {
		t.Fatalf("expected preview JSON to contain cli launch bucket, got:\n%s", stResp.Status.PreviewJSON)
	}

	// `arcmd telemetry off --all` disables usage, crash, and auto-check and removes telemetry.json.
	var offOut, offErr bytes.Buffer
	code, handled = dispatchCLI([]string{"telemetry", "off", "--all"}, cfg, strings.NewReader(""), &offOut, &offErr)
	if !handled || code != 0 {
		t.Fatalf("telemetry off failed: code=%d stderr=%s", code, offErr.String())
	}
	if _, err := os.Stat(filepath.Join(cfg.ConfigDir, "telemetry.json")); !os.IsNotExist(err) {
		t.Fatalf("expected telemetry.json removed after telemetry off, stat err=%v", err)
	}
	p, err := (prefs.Store{Path: filepath.Join(cfg.ConfigDir, "prefs.json")}).Load()
	if err != nil {
		t.Fatalf("load prefs: %v", err)
	}
	if !p.TelemetryDisabled || !p.CrashReportDisabled || !p.NoAutoCheckUpdate {
		t.Fatalf("expected prefs updated to disabled: %+v", p)
	}
}

func TestCLITelemetryEnvDisabledSuppressesNoticeAndFile(t *testing.T) {
	clearCLITelemetryEnv(t)
	t.Setenv("ARCMD_TELEMETRY", "off")

	dir := t.TempDir()
	cfg := app.Config{
		ConfigDir:    filepath.Join(dir, "config"),
		DocumentsDir: filepath.Join(dir, "spaces"),
	}
	var out, errBuf bytes.Buffer
	code, handled := dispatchCLI([]string{"spaces"}, cfg, strings.NewReader(""), &out, &errBuf)
	if !handled || code != 0 {
		t.Fatalf("spaces failed: code=%d stderr=%s", code, errBuf.String())
	}
	if strings.Contains(errBuf.String(), "arcmd telemetry off") {
		t.Fatalf("expected no notice when ARCMD_TELEMETRY=off, got %q", errBuf.String())
	}
	if _, err := os.Stat(filepath.Join(cfg.ConfigDir, "telemetry.json")); !os.IsNotExist(err) {
		t.Fatalf("expected no telemetry.json created when ARCMD_TELEMETRY=off, stat err=%v", err)
	}
}

func TestCLITelemetryOfflineFreshConfigDoesNotCreateSpaces(t *testing.T) {
	clearCLITelemetryEnv(t)
	dir := t.TempDir()
	cfg := app.Config{
		ConfigDir:    filepath.Join(dir, "config"),
		DocumentsDir: filepath.Join(dir, "spaces"),
	}

	// Offline `arcmd telemetry status` on a brand-new ConfigDir must be strictly read-only:
	// no spaces.json, no telemetry.json, and no DocumentsDir/Welcome.md created.
	var stOut, stErr bytes.Buffer
	code, handled := dispatchCLI([]string{"telemetry", "status", "--json"}, cfg, strings.NewReader(""), &stOut, &stErr)
	if !handled || code != 0 {
		t.Fatalf("telemetry status failed: code=%d stderr=%s", code, stErr.String())
	}
	var stResp struct {
		Live   bool `json:"live"`
		Status struct {
			UsageEnabled     bool   `json:"usage_enabled"`
			CrashEnabled     bool   `json:"crash_enabled"`
			AutoCheckEnabled bool   `json:"auto_check_enabled"`
			PreviewJSON      string `json:"preview_json"`
		} `json:"status"`
	}
	if err := json.Unmarshal(stOut.Bytes(), &stResp); err != nil {
		t.Fatalf("unmarshal status JSON: %v\n%s", err, stOut.String())
	}
	if stResp.Live {
		t.Fatal("expected offline status (live=false)")
	}
	if !stResp.Status.UsageEnabled || !stResp.Status.CrashEnabled || !stResp.Status.AutoCheckEnabled {
		t.Fatalf("unexpected default status: %+v", stResp.Status)
	}
	if stResp.Status.PreviewJSON != "{}" {
		t.Fatalf("expected empty preview on fresh dir, got %q", stResp.Status.PreviewJSON)
	}
	for _, path := range []string{
		filepath.Join(cfg.ConfigDir, "spaces.json"),
		filepath.Join(cfg.ConfigDir, "telemetry.json"),
		cfg.DocumentsDir,
	} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("read-only telemetry status must not create %s (stat err=%v)", path, err)
		}
	}

	// Offline `arcmd telemetry off --all` must update prefs without creating spaces.json or DocumentsDir.
	var offOut, offErr bytes.Buffer
	code, handled = dispatchCLI([]string{"telemetry", "off", "--all", "--json"}, cfg, strings.NewReader(""), &offOut, &offErr)
	if !handled || code != 0 {
		t.Fatalf("telemetry off failed: code=%d stderr=%s", code, offErr.String())
	}
	for _, path := range []string{
		filepath.Join(cfg.ConfigDir, "spaces.json"),
		cfg.DocumentsDir,
	} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("offline telemetry off must not create %s (stat err=%v)", path, err)
		}
	}
	p, err := (prefs.Store{Path: filepath.Join(cfg.ConfigDir, "prefs.json")}).Load()
	if err != nil {
		t.Fatalf("load prefs: %v", err)
	}
	if !p.TelemetryDisabled || !p.CrashReportDisabled || !p.NoAutoCheckUpdate {
		t.Fatalf("expected all three toggles disabled in prefs: %+v", p)
	}
}

// `arcmd mcp` runs for hours. Turning statistics off in the meantime must
// reach it, whatever it is asked to do afterwards.
func TestCLITelemetryOffReachesRunningMCP(t *testing.T) {
	clearCLITelemetryEnv(t)
	t.Setenv(agentmcp.EnvLoopbackAddr, "")
	dir := t.TempDir()
	cfg := app.Config{
		ConfigDir:    filepath.Join(dir, "config"),
		DocumentsDir: filepath.Join(dir, "spaces"),
	}
	usage := filepath.Join(cfg.ConfigDir, "telemetry.json")

	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	done := make(chan int, 1)
	go func() {
		code := runMCP(cfg, inR, outW, io.Discard)
		_ = outW.Close()
		done <- code
	}()
	replies := bufio.NewReader(outR)
	call := func(id int) {
		t.Helper()
		fmt.Fprintf(inW, `{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"arcmd_status","arguments":{}}}`+"\n", id)
		line, err := replies.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(line, `"isError":true`) || !strings.Contains(line, `"result"`) {
			t.Fatalf("tool call %d failed: %s", id, line)
		}
	}

	call(1)
	if _, err := os.Stat(usage); err != nil {
		t.Fatalf("expected telemetry.json while statistics are on: %v", err)
	}
	if _, err := offlineTelemetryOff(cfg, false); err != nil {
		t.Fatal(err)
	}
	call(2)
	if _, err := os.Stat(usage); !os.IsNotExist(err) {
		t.Fatalf("a tool call brought telemetry.json back, stat err=%v", err)
	}
	_ = inW.Close()
	if code := <-done; code != 0 {
		t.Fatalf("arcmd mcp exited with %d", code)
	}
	if _, err := os.Stat(usage); !os.IsNotExist(err) {
		t.Fatalf("leaving arcmd mcp brought telemetry.json back, stat err=%v", err)
	}
}

// A prefs.json that cannot be read may say that statistics are off.
func TestCLITelemetryStaysOffWithUnreadablePrefs(t *testing.T) {
	clearCLITelemetryEnv(t)
	for name, content := range map[string]string{
		"damaged":       `{"version": 1, "telemetryDisabled": tr`,
		"newer version": `{"version": 99, "telemetryDisabled": true}`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			cfg := app.Config{
				ConfigDir:    filepath.Join(dir, "config"),
				DocumentsDir: filepath.Join(dir, "spaces"),
			}
			if err := os.MkdirAll(cfg.ConfigDir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(cfg.ConfigDir, "prefs.json"), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			var out, errBuf bytes.Buffer
			if code, _ := dispatchCLI([]string{"spaces"}, cfg, strings.NewReader(""), &out, &errBuf); code != 0 {
				t.Fatalf("spaces failed: code=%d stderr=%s", code, errBuf.String())
			}
			if _, err := os.Stat(filepath.Join(cfg.ConfigDir, "telemetry.json")); !os.IsNotExist(err) {
				t.Fatalf("recorded statistics with unreadable preferences, stat err=%v", err)
			}
			st := offlineTelemetryStatus(cfg)
			if st["usage_enabled"] != false || st["crash_enabled"] != false {
				t.Fatalf("status = %v, want statistics and crash reports off", st)
			}
		})
	}
}
