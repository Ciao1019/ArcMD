package telemetry

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestContractEnumsMatchCodeWhitelist(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "contract", "enums.json"))
	if err != nil {
		t.Fatalf("read enums.json: %v", err)
	}
	var enums struct {
		Features []string `json:"features"`
		CrashOps []string `json:"crash_ops"`
		Plugins  []string `json:"plugins"`
		AI       []string `json:"ai_provider"`
	}
	if err := json.Unmarshal(data, &enums); err != nil {
		t.Fatalf("unmarshal enums.json: %v", err)
	}
	if len(enums.Features) != len(validFeatures) {
		t.Fatalf("feature count mismatch: enums=%d code=%d", len(enums.Features), len(validFeatures))
	}
	for _, k := range enums.Features {
		if !IsValidFeature(k) {
			t.Fatalf("missing feature %q in code whitelist", k)
		}
	}
	if len(enums.CrashOps) != len(validCrashOps) {
		t.Fatalf("crash_ops count mismatch: enums=%d code=%d", len(enums.CrashOps), len(validCrashOps))
	}
	for _, op := range enums.CrashOps {
		if !IsValidCrashOp(op) {
			t.Fatalf("missing crash op %q in code whitelist", op)
		}
	}
	for _, p := range enums.Plugins {
		if !validOfficialPlugins[p] {
			t.Fatalf("missing plugin %q in code whitelist", p)
		}
	}
	for _, ai := range enums.AI {
		if !validAIProviders[ai] {
			t.Fatalf("missing ai_provider %q in code whitelist", ai)
		}
	}
}

func clearTestEnv(t *testing.T) {
	t.Helper()
	t.Setenv("ARCMD_TELEMETRY", "")
	t.Setenv("DO_NOT_TRACK", "")
	t.Setenv("CI", "")
	t.Setenv("ARCMD_HOME", "")
	t.Setenv("ARCMD_TELEMETRY_URL", "")
}

func TestPreviewMatchesExactSentJSONAndConcurrentProcessesDoNotLoseCounts(t *testing.T) {
	clearTestEnv(t)
	dir := t.TempDir()
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)

	var receivedBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/usage" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		receivedBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	// Simulate Desktop + MCP + CLI concurrent writes into the same ConfigDir.
	desktop := Open(Options{
		ConfigDir:    dir,
		AppVersion:   "1.0.3",
		Locale:       "zh-Hans",
		UpdateMode:   UpdateModeSelf,
		Enabled:      true,
		BaseURL:      srv.URL,
		AllowInTests: true,
		NowFn:        func() time.Time { return now },
	})
	mcpRec := Open(Options{
		ConfigDir:    dir,
		AppVersion:   "1.0.3",
		Locale:       "zh-Hans",
		UpdateMode:   UpdateModeSelf,
		Enabled:      true,
		BaseURL:      srv.URL,
		AllowInTests: true,
		NowFn:        func() time.Time { return now },
	})

	desktop.RecordLaunch("gui")
	desktop.AddActiveSeconds(600)
	desktop.Inc(FeatMarkdownOpen)
	desktop.UpdateSnapshot(EnvSnapshot{SpacesCount: 2, MaxSpaceDocs: 120, AIProvider: "deepseek"})

	mcpRec.RecordLaunch("mcp")
	for i := 0; i < 5; i++ {
		mcpRec.Inc(FeatMCPCall)
	}
	if err := mcpRec.Save(); err != nil {
		t.Fatalf("mcp Save: %v", err)
	}
	// Desktop saves AFTER MCP: must merge rather than overwrite MCP's 5 calls.
	if err := desktop.Save(); err != nil {
		t.Fatalf("desktop Save: %v", err)
	}

	previewRaw, ok := desktop.NextUsageJSON()
	if !ok {
		t.Fatal("expected NextUsageJSON to be present")
	}
	if err := desktop.FlushUsage(context.Background(), true); err != nil {
		t.Fatalf("FlushUsage: %v", err)
	}
	if string(previewRaw) != string(receivedBody) {
		t.Fatalf("preview JSON != sent JSON:\npreview=%s\nsent=%s", previewRaw, receivedBody)
	}

	var parsed UsagePayload
	if err := json.Unmarshal(receivedBody, &parsed); err != nil {
		t.Fatalf("unmarshal sent payload: %v", err)
	}
	if parsed.Launches["gui"] != "1" || parsed.Launches["mcp"] != "1" {
		t.Fatalf("lost launch counts across processes: %#v", parsed.Launches)
	}
	if parsed.Features[FeatMCPCall] != "2-5" || parsed.Features[FeatMarkdownOpen] != "1" {
		t.Fatalf("lost feature counts across processes: %#v", parsed.Features)
	}
	if parsed.ActiveTime != "5-30m" || parsed.Spaces != "2-3" || parsed.Docs != "100-499" {
		t.Fatalf("unexpected buckets: %+v", parsed)
	}
}

func TestPingWMFlagsAndClockRollback(t *testing.T) {
	clearTestEnv(t)
	dir := t.TempDir()
	now := time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC) // 2026-W53 Thu

	var pings []PingPayload
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p PingPayload
		_ = json.NewDecoder(r.Body).Decode(&p)
		pings = append(pings, p)
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	rec := Open(Options{
		ConfigDir:    dir,
		AppVersion:   "1.0.3",
		Enabled:      false, // Ping must still fire when usage telemetry is OFF!
		BaseURL:      srv.URL,
		AllowInTests: true,
		NowFn:        func() time.Time { return now },
	})

	// Day 1: first ever ping -> d=true, w=true, m=true
	if err := rec.SendPing(context.Background(), true); err != nil {
		t.Fatalf("ping 1: %v", err)
	}
	// Same day: must not resend
	if err := rec.SendPing(context.Background(), true); err != nil {
		t.Fatalf("ping same day: %v", err)
	}
	// Clock rollback to Dec 30: must not resend
	now = time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)
	if err := rec.SendPing(context.Background(), true); err != nil {
		t.Fatalf("ping rollback: %v", err)
	}
	// Next day Jan 1, 2027 (still 2026-W53 Fri, new month!) -> d=true, w=false, m=true
	now = time.Date(2027, 1, 1, 8, 0, 0, 0, time.UTC)
	if err := rec.SendPing(context.Background(), true); err != nil {
		t.Fatalf("ping new month: %v", err)
	}
	// Jan 4, 2027 (2027-W01 Mon, same month!) -> d=true, w=true, m=false
	now = time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	if err := rec.SendPing(context.Background(), true); err != nil {
		t.Fatalf("ping new week: %v", err)
	}

	if len(pings) != 3 {
		t.Fatalf("expected 3 pings, got %d: %+v", len(pings), pings)
	}
	if !(pings[0].D && pings[0].W && pings[0].M) {
		t.Fatalf("ping 0 unexpected: %+v", pings[0])
	}
	if !(pings[1].D && !pings[1].W && pings[1].M) {
		t.Fatalf("ping 1 (new month same ISO week) unexpected: %+v", pings[1])
	}
	if !(pings[2].D && pings[2].W && !pings[2].M) {
		t.Fatalf("ping 2 (new ISO week same month) unexpected: %+v", pings[2])
	}
}

func TestOptoutOrderNoIDAndDisableReopenExisting(t *testing.T) {
	clearTestEnv(t)
	dir := t.TempDir()
	now := time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC)

	var optouts []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		_ = json.NewDecoder(r.Body).Decode(&m)
		optouts = append(optouts, m)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	rec := Open(Options{
		ConfigDir:    dir,
		AppVersion:   "1.0.3",
		Enabled:      true,
		BaseURL:      srv.URL,
		AllowInTests: true,
		NowFn:        func() time.Time { return now },
	})
	rec.RecordLaunch("gui")
	_ = rec.Save()

	// Disable usage first -> sends 1 optout (new, no install_id)
	age := rec.InstallAgeBucket()
	rec.SetEnabled(false)
	rec.SendOptout(context.Background(), OptoutToggleUsage, age, false)
	// Then disable auto_check while usage is already OFF -> must NOT send second optout
	rec.SendOptout(context.Background(), OptoutToggleAutoCheck, age, false)

	if len(optouts) != 1 {
		t.Fatalf("expected 1 optout when usage turned off first, got %d: %#v", len(optouts), optouts)
	}
	if _, hasID := optouts[0]["install_id"]; hasID {
		t.Fatal("optout payload must not contain install_id")
	}
	if optouts[0]["install_age"] != InstallAgeNew || optouts[0]["toggle"] != OptoutToggleUsage {
		t.Fatalf("unexpected optout body: %#v", optouts[0])
	}

	// Re-enabling usage must generate a new install_id marked "existing".
	rec.SetEnabled(true)
	rec.RecordLaunch("gui")
	_ = rec.Save()
	raw, ok := rec.NextUsageJSON()
	if !ok {
		t.Fatal("expected usage payload after re-enable")
	}
	var p UsagePayload
	_ = json.Unmarshal(raw, &p)
	if p.InstallKind != InstallKindExisting {
		t.Fatalf("expected re-enabled install_kind=existing, got %q", p.InstallKind)
	}
}

func TestRetired410StopsCurrentVersionAndRecoversOnUpgrade(t *testing.T) {
	clearTestEnv(t)
	dir := t.TempDir()
	now := time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC)

	var mu sync.Mutex
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		mu.Unlock()
		if r.URL.Path == "/api/v1/ping" {
			var p PingPayload
			_ = json.NewDecoder(r.Body).Decode(&p)
			if p.AppVersion == "1.0.3" {
				w.WriteHeader(http.StatusGone)
				_, _ = w.Write([]byte(`{"retired":true}`))
				return
			}
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	rec1 := Open(Options{
		ConfigDir:    dir,
		AppVersion:   "1.0.3",
		Enabled:      true,
		BaseURL:      srv.URL,
		AllowInTests: true,
		NowFn:        func() time.Time { return now },
	})
	_ = rec1.SendPing(context.Background(), true)
	if !rec1.IsRetired() {
		t.Fatal("expected version 1.0.3 to be marked retired")
	}
	// Further sends on 1.0.3 must do nothing.
	rec1.RecordLaunch("gui")
	_ = rec1.FlushUsage(context.Background(), true)
	_ = rec1.SendPing(context.Background(), true)
	if calls != 1 {
		t.Fatalf("expected no requests after 410 retired, got %d calls", calls)
	}

	// Upgrading to 1.0.4 automatically resumes telemetry.
	rec2 := Open(Options{
		ConfigDir:    dir,
		AppVersion:   "1.0.4",
		Enabled:      true,
		BaseURL:      srv.URL,
		AllowInTests: true,
		NowFn:        func() time.Time { return now },
	})
	if rec2.IsRetired() {
		t.Fatal("upgraded version 1.0.4 should not be retired")
	}
	_ = rec2.SendPing(context.Background(), true)
	if calls != 2 {
		t.Fatalf("expected upgraded version to resume sending, got %d calls", calls)
	}
}

func TestCrashLogParsingAndSessionHarvest(t *testing.T) {
	clearTestEnv(t)
	// 1. Go 1.27.5 fatal concurrent map (empty first line, internal/runtime/maps.fatal)
	fatalRaw := "\ngoroutine 1 [running]:\ninternal/runtime/maps.fatal({0x102a, 0x20})\n\truntime/panic.go:1195 +0x3c\ngithub.com/Ciao1019/ArcMD/internal/search.(*Index).Query(0x14000, {0x102b, 0x4})\n\tgithub.com/Ciao1019/ArcMD/internal/search/index.go:214 +0x120\n"
	kind, msg, frames, ok := ParseGoCrashLog(fatalRaw)
	if !ok || kind != CrashKindFatal || msg != "concurrent_map" || len(frames) != 2 {
		t.Fatalf("unexpected fatal parse: ok=%v kind=%q msg=%q frames=%+v", ok, kind, msg, frames)
	}
	if frames[1].Func != "github.com/Ciao1019/ArcMD/internal/search.(*Index).Query" {
		t.Fatalf("expected stripped args on func, got %q", frames[1].Func)
	}

	// 2. Panic with user path in message -> message must collapse to "other", absolute path frame stripped.
	panicRaw := "panic: open /Users/alice/secret.md: permission denied\n\ngoroutine 1 [running]:\ngithub.com/egoist/mygo/ui.For[...].func4.1(0x1?)\n\tgithub.com/egoist/mygo@v1.0.0-beta.15/ui/flow.go:590 +0x20\nmain.bad()\n\t/Users/alice/local.go:12 +0x10\n"
	kind, msg, frames, ok = ParseGoCrashLog(panicRaw)
	if !ok || kind != CrashKindPanic || msg != "other" || len(frames) != 1 {
		t.Fatalf("unexpected panic parse: ok=%v kind=%q msg=%q frames=%+v", ok, kind, msg, frames)
	}

	// 3. HarvestPreviousCrash reads version + ops from crash-session.jsonl before installCrashLog.
	dir := t.TempDir()
	sess := StartCrashSession(dir, "1.0.2", "15.2", true)
	sess.RecordOp(OpOpenDoc)
	sess.RecordOp("not_in_whitelist")
	sess.RecordOp(OpToggleMindmap)
	sess.Close()

	_ = os.WriteFile(filepath.Join(dir, "crash.log"), []byte(fatalRaw), 0o600)
	now := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)
	if err := HarvestPreviousCrash(dir, "1.0.3", true, now); err != nil {
		t.Fatalf("HarvestPreviousCrash: %v", err)
	}
	st := readCrashState(filepath.Join(dir, crashStateFileName))
	if len(st.Pending) != 1 {
		t.Fatalf("expected 1 harvested crash, got %d", len(st.Pending))
	}
	if st.Pending[0].AppVersion != "1.0.2" {
		t.Fatalf("expected version from crash-session.jsonl (1.0.2), got %q", st.Pending[0].AppVersion)
	}
	if len(st.Pending[0].Ops) != 2 || st.Pending[0].Ops[0] != OpOpenDoc || st.Pending[0].Ops[1] != OpToggleMindmap {
		t.Fatalf("unexpected harvested ops: %#v", st.Pending[0].Ops)
	}
}

func TestEnvDisabledSuppressesAllFourUploads(t *testing.T) {
	for _, env := range []struct{ k, v string }{
		{"ARCMD_TELEMETRY", "off"},
		{"DO_NOT_TRACK", "1"},
		{"CI", "true"},
	} {
		t.Run(env.k+"="+env.v, func(t *testing.T) {
			clearTestEnv(t)
			t.Setenv(env.k, env.v)
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				w.WriteHeader(http.StatusAccepted)
			}))
			defer srv.Close()

			dir := t.TempDir()
			opts := Options{
				ConfigDir:    dir,
				AppVersion:   "1.0.3",
				Enabled:      true,
				BaseURL:      srv.URL,
				AllowInTests: true,
			}
			rec := Open(opts)
			rec.RecordLaunch("gui")
			_ = rec.Save()
			_ = rec.FlushUsage(context.Background(), true)
			_ = rec.SendPing(context.Background(), true)
			rec.SendOptout(context.Background(), OptoutToggleUsage, InstallAgeNew, true)
			_ = FlushCrashes(context.Background(), opts)

			if calls != 0 {
				t.Fatalf("expected 0 requests when %s=%s, got %d", env.k, env.v, calls)
			}
		})
	}
}
