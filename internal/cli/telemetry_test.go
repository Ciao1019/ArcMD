package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
