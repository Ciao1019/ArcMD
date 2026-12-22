package app

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/cards"
	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func drainAsyncCallbacks(t *testing.T, tt *ui.Tester, mgr *cardThumbManager, ch chan func()) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		drained := false
		for {
			select {
			case fn := <-ch:
				fn()
				drained = true
			default:
				goto checkFlush
			}
		}
	checkFlush:
		if drained {
			tt.Frame()
			continue
		}
		mgr.Flush()
		select {
		case fn := <-ch:
			fn()
			tt.Frame()
		default:
			tt.Frame()
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out draining async card image callbacks")
		}
	}
}

func TestCardV8WarmSwitchNoFlashNoRemount(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Resize(1400, 860)
	sp := a.state.ActiveSpace()
	assetsDir := filepath.Join(sp.Root, cards.DirName, "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	writeAsset := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(assetsDir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Card A matches the reported aspect ratios (portrait cover PNG + 3 large body JPEGs).
	writeAsset("a-cover.png", encodeSolidPNG(t, 928, 1232, color.RGBA{R: 210, G: 60, B: 60, A: 255}))
	writeAsset("a-body1.jpg", encodeSolidJPEG(t, 1440, 3202, color.RGBA{R: 50, G: 170, B: 80, A: 255}))
	writeAsset("a-body2.jpg", encodeSolidJPEG(t, 4000, 2280, color.RGBA{R: 50, G: 90, B: 210, A: 255}))
	writeAsset("a-body3.jpg", encodeSolidJPEG(t, 5450, 2500, color.RGBA{R: 200, G: 150, B: 40, A: 255}))

	// Card B with distinct cover + body JPEG.
	writeAsset("b-cover.png", encodeSolidPNG(t, 928, 1232, color.RGBA{R: 150, G: 60, B: 200, A: 255}))
	writeAsset("b-body1.jpg", encodeSolidJPEG(t, 1800, 1200, color.RGBA{R: 40, G: 180, B: 180, A: 255}))

	cardA, _, err := cards.Save(sp.Root, cards.Card{
		SpaceID: sp.ID,
		Title:   "Card Alpha",
		Kind:    cards.KindMixed,
		Cover:   "assets/a-cover.png",
		Body:    "![cover](assets/a-cover.png)\n\nIntro paragraph.\n\n![b1](assets/a-body1.jpg)\n\n![b2](assets/a-body2.jpg)\n\n![b3](assets/a-body3.jpg)",
	})
	if err != nil {
		t.Fatal(err)
	}
	cardB, _, err := cards.Save(sp.Root, cards.Card{
		SpaceID: sp.ID,
		Title:   "Card Beta",
		Kind:    cards.KindMixed,
		Cover:   "assets/b-cover.png",
		Body:    "![cover](assets/b-cover.png)\n\nBeta text.\n\n![bb1](assets/b-body1.jpg)",
	})
	if err != nil {
		t.Fatal(err)
	}
	a.refreshCards()

	callbacks := make(chan func(), 256)
	a.search.async = true
	a.runAsync = func(fn func()) { callbacks <- fn }
	mgr := a.cardThumbMgr()

	a.openCardsLibrary()
	tt.Frame()
	drainAsyncCallbacks(t, tt, mgr, callbacks)

	// Open Card A and let its cover, strip, and body images decode.
	genBefore := a.cardImageGen
	a.selectLibraryCard(cardA)
	tt.Frame()
	edA := a.cardUI.detailEd
	if edA == nil {
		t.Fatal("expected detail editor for Card A")
	}
	drainAsyncCallbacks(t, tt, mgr, callbacks)

	if a.cardImageGen != genBefore {
		t.Fatalf("detail image completion triggered %d detail remount(s) via cardImageGen", a.cardImageGen-genBefore)
	}
	if a.cardUI.detailEd != edA {
		t.Fatal("Card A detail editor was replaced during image decode")
	}

	// Repainting one button must not unsubscribe a sibling that still
	// awaits its own decode. Check actual pixels, not just cache membership.
	checkStrip := func() {
		t.Helper()
		frame := tt.Image()
		for i, want := range []color.RGBA{{210, 60, 60, 255}, {50, 170, 80, 255}, {50, 90, 210, 255}, {200, 150, 40, 255}} {
			r, ok := tt.Find(fmt.Sprintf("设为封面 %d", i+1))
			if !ok {
				t.Fatalf("missing strip button %d", i)
			}
			got := frame.RGBAAt(int(r.X+r.W/2), int(r.Y+r.H/2))
			if d := max(int(got.R)-int(want.R), int(want.R)-int(got.R), int(got.G)-int(want.G), int(want.G)-int(got.G), int(got.B)-int(want.B), int(want.B)-int(got.B)); d > 10 {
				t.Fatalf("strip %d got %v, want %v", i, got, want)
			}
		}
	}
	checkStrip()
	// Switch to Card B and settle.
	a.selectLibraryCard(cardB)
	tt.Frame()
	drainAsyncCallbacks(t, tt, mgr, callbacks)

	// Record decode count before returning to Card A.
	mgr.mu.Lock()
	decodesBeforeReturn := mgr.stats.decodes
	mgr.mu.Unlock()

	// Switch back to Card A and inspect frame 1 BEFORE any async callbacks run!
	a.selectLibraryCard(cardA)
	tt.Frame()

	checkStrip()
	if a.cardUI.detailEd != edA {
		t.Fatal("expected warm return to Card A to reuse parked detail editor")
	}
	if a.cardImageGen != genBefore {
		t.Fatalf("unexpected cardImageGen bump on warm return: %d -> %d", genBefore, a.cardImageGen)
	}

	// Verify cover and first visible body image are immediately resident from cache (no blank flash!).
	for _, relURL := range []string{"assets/a-cover.png", "assets/a-body1.jpg"} {
		full := filepath.Join(sp.Root, cards.DirName, filepath.FromSlash(relURL))
		info, stErr := os.Stat(full)
		if stErr != nil {
			t.Fatal(stErr)
		}
		res, exact, ok := mgr.LookupBest(full, cardDetailBucket(340, a.windowScale()), info.ModTime().UnixNano(), info.Size())
		if !ok || !exact || res.Bitmap == nil || !res.FromCache {
			t.Fatalf("warm return missed detail cache for %s: ok=%v exact=%v bmp=%v fromCache=%v", relURL, ok, exact, res.Bitmap != nil, res.FromCache)
		}
		if relURL == "assets/a-body1.jpg" && (res.Width != 1440 || res.Height != 3202) {
			t.Fatalf("expected logical dimensions 1440x3202 preserved, got %dx%d", res.Width, res.Height)
		}
	}

	// Verify all 4 cover strip items hit cache immediately (0 empty strip items).
	for _, relURL := range cards.AllImages(cardA.Body) {
		full := filepath.Join(sp.Root, cards.DirName, filepath.FromSlash(relURL))
		info, stErr := os.Stat(full)
		if stErr != nil {
			t.Fatal(stErr)
		}
		res, ok := mgr.Lookup(full, cardThumbStripSide, info.ModTime().UnixNano(), info.Size())
		if !ok || res.Bitmap == nil {
			t.Fatalf("strip thumbnail missed warm cache on return for %s", relURL)
		}
	}

	// Verify body editor's first image loaded synchronously without Loading/blank state.
	bodyRes := a.loadCardDetailImage(cardA, "assets/a-body1.jpg", cardDetailBucket(340, a.windowScale()), true, nil)
	if bodyRes.Loading || bodyRes.Bitmap == nil || !bodyRes.FromCache {
		t.Fatalf("first body image flashed loading/blank on warm return: %+v", bodyRes)
	}

	drainAsyncCallbacks(t, tt, mgr, callbacks)
	mgr.mu.Lock()
	decodesAfterReturn := mgr.stats.decodes
	mgr.mu.Unlock()
	if decodesAfterReturn != decodesBeforeReturn {
		t.Fatalf("warm return to Card A triggered %d unexpected re-decode(s)", decodesAfterReturn-decodesBeforeReturn)
	}
}

func TestCardV8PickerWarmSwitch(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Resize(1280, 820)
	sp := a.state.ActiveSpace()
	assetsDir := filepath.Join(sp.Root, cards.DirName, "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(assetsDir, "p1.jpg"), encodeSolidJPEG(t, 1200, 900, color.RGBA{R: 220, G: 80, B: 60, A: 255}), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(assetsDir, "p2.jpg"), encodeSolidJPEG(t, 1200, 900, color.RGBA{R: 60, G: 120, B: 220, A: 255}), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := cards.Save(sp.Root, cards.Card{
		SpaceID: sp.ID,
		Title:   "Picker A",
		Kind:    cards.KindMixed,
		Body:    "Alpha\n\n![p1](assets/p1.jpg)",
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := cards.Save(sp.Root, cards.Card{
		SpaceID: sp.ID,
		Title:   "Picker B",
		Kind:    cards.KindMixed,
		Body:    "Beta\n\n![p2](assets/p2.jpg)",
	}); err != nil {
		t.Fatal(err)
	}
	a.refreshCards()

	callbacks := make(chan func(), 128)
	a.search.async = true
	a.runAsync = func(fn func()) { callbacks <- fn }
	mgr := a.cardThumbMgr()

	a.openCardPicker()
	tt.Frame()
	drainAsyncCallbacks(t, tt, mgr, callbacks)

	genBefore := a.cardImageGen
	firstEd := a.cardPicker.detailEd
	if firstEd == nil {
		t.Fatal("expected picker detail editor")
	}
	// Switch to second item in picker.
	a.cardPicker.selected = 1
	a.modelChanged()
	tt.Frame()
	drainAsyncCallbacks(t, tt, mgr, callbacks)

	// Switch back to first item: frame 1 must reuse editor and cached detail preview immediately.
	a.cardPicker.selected = 0
	a.modelChanged()
	tt.Frame()
	if a.cardPicker.detailEd != firstEd {
		t.Fatal("expected picker warm return to reuse parked editor")
	}
	if a.cardImageGen != genBefore {
		t.Fatalf("picker image decode triggered remount via cardImageGen: %d -> %d", genBefore, a.cardImageGen)
	}
}

func TestCardV8DetailLRUAndBudgetProtection(t *testing.T) {
	dir := t.TempDir()
	cacheDir := t.TempDir()
	m := newCardThumbManager(cacheDir)
	defer m.Close()

	// Create 15 distinct images (~1024x512 = 2 MiB each at detail tier).
	imgBytes := encodeSolidJPEG(t, 1024, 512, color.RGBA{R: 80, G: 140, B: 200, A: 255})
	files := make([]string, 15)
	stats := make([]os.FileInfo, 15)
	for i := range files {
		p := filepath.Join(dir, fmt.Sprintf("img-%02d.jpg", i))
		if err := os.WriteFile(p, imgBytes, 0o644); err != nil {
			t.Fatal(err)
		}
		st, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		files[i] = p
		stats[i] = st
	}

	// Put 12 cards (0..11) into the 12-card recent LRU.
	for i := range 12 {
		m.DecodeSyncCard(files[i], fmt.Sprintf("card:%d", i), true, cardDetailTier1024, stats[i].ModTime().UnixNano(), stats[i].Size())
	}

	// Promote card 0 (recent hit) and mark card 1 as visible.
	m.TouchDetailCard("card:0", []string{files[0]})
	m.SetVisibleDetailCards([]string{"card:1"}, []string{files[1]})

	// Share files[2] between card 2 and card 12 (dedup shared image key).
	m.DecodeSyncCard(files[2], "card:12", true, cardDetailTier1024, stats[2].ModTime().UnixNano(), stats[2].Size())

	// Add card 13 and card 14, exceeding the 12-card LRU depth.
	m.DecodeSyncCard(files[13], "card:13", true, cardDetailTier1024, stats[13].ModTime().UnixNano(), stats[13].Size())
	m.DecodeSyncCard(files[14], "card:14", true, cardDetailTier1024, stats[14].ModTime().UnixNano(), stats[14].Size())

	// Card 0 (promoted), card 1 (visible), and shared files[2] (referenced by card 12) must survive!
	for _, idx := range []int{0, 1, 2} {
		res, exact, ok := m.LookupBest(files[idx], cardDetailTier1024, stats[idx].ModTime().UnixNano(), stats[idx].Size())
		if !ok || !exact || res.Bitmap == nil {
			t.Fatalf("expected protected/promoted/shared file %d to stay in detail cache", idx)
		}
	}

	// Oldest unpromoted non-visible card (card 3) was evicted from detailMem,
	// yet its tiny blurred preview remains warm in tinyMem (graceful degradation).
	res, exact, ok := m.LookupBest(files[3], cardDetailTier1024, stats[3].ModTime().UnixNano(), stats[3].Size())
	if !ok || exact || res.Bitmap == nil || !res.IsPreview {
		t.Fatalf("expected evicted detail entry to degrade cleanly to tiny preview: ok=%v exact=%v isPreview=%v bmp=%v", ok, exact, res.IsPreview, res.Bitmap != nil)
	}

	// Verify budget enforcement: shrink detailBudget to 5 MiB (fits ~2 entries),
	// protect visible card 1, and confirm detailBytes drops within budget while
	// keeping visible card 1 intact.
	m.mu.Lock()
	m.detailBudget = 5 << 20
	m.evictDetailLocked()
	bytesNow := m.detailBytes
	m.mu.Unlock()
	if bytesNow > 5<<20 {
		t.Fatalf("detail cache exceeded budget: got %d bytes, want <= %d", bytesNow, 5<<20)
	}
	if res, exact, ok := m.LookupBest(files[1], cardDetailTier1024, stats[1].ModTime().UnixNano(), stats[1].Size()); !ok || !exact || res.Bitmap == nil {
		t.Fatal("visible card detail image was evicted under budget pressure")
	}
}

func TestCardV8InvalidationAllTiersAndStaleDecodeDrop(t *testing.T) {
	dir := t.TempDir()
	cacheDir := t.TempDir()
	file := filepath.Join(dir, "photo.png")
	red := encodeSolidPNG(t, 900, 600, color.RGBA{R: 230, G: 20, B: 20, A: 255})
	blue := encodeSolidPNG(t, 900, 600, color.RGBA{R: 20, G: 40, B: 230, A: 255})
	padSize := max(len(red), len(blue))
	mod := time.Unix(1700001234, 0)
	writeSameMeta := func(b []byte) {
		t.Helper()
		padded := append(append([]byte(nil), b...), make([]byte, padSize-len(b))...)
		if err := os.WriteFile(file, padded, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(file, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	writeSameMeta(red)

	m := newCardThumbManager(cacheDir)
	defer m.Close()

	// Warm detail + tiny + grid tiers.
	m.DecodeSyncCard(file, "card:x", true, cardDetailTier1024, mod.UnixNano(), int64(padSize))
	m.DecodeSync(file, true, cardThumbGridSide, mod.UnixNano(), int64(padSize))

	// Replace with blue using identical mtime & size, then invalidate.
	writeSameMeta(blue)
	m.InvalidateFile(file)

	if _, _, ok := m.LookupBest(file, cardDetailTier1024, mod.UnixNano(), int64(padSize)); ok {
		t.Fatal("InvalidateFile did not clear all tiers (detail/grid/tiny)")
	}

	// Verify stale in-flight decode is dropped if invalidated mid-decode.
	entered := make(chan struct{})
	release := make(chan struct{})
	m.beforeDecode = func(full string, _ cardThumbPriority) {
		if full == file {
			close(entered)
			<-release
		}
	}
	delivered := false
	if !m.Enqueue(cardThumbRequest{
		full:     file,
		cardKey:  "card:x",
		local:    true,
		maxSide:  cardDetailTier1024,
		modNano:  mod.UnixNano(),
		size:     int64(padSize),
		priority: cardThumbPriVisible,
		onDone:   func(editor.ImageResource) { delivered = true },
	}) {
		t.Fatal("failed to enqueue detail decode")
	}
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("worker never entered beforeDecode")
	}
	m.InvalidateFile(file)
	close(release)
	m.Flush()

	if delivered {
		t.Fatal("stale in-flight decode invoked waiter after InvalidateFile")
	}
	if m.stats.staleDropped == 0 {
		t.Fatalf("expected staleDropped > 0, got %+v", m.stats)
	}
	if _, _, ok := m.LookupBest(file, cardDetailTier1024, mod.UnixNano(), int64(padSize)); ok {
		t.Fatal("stale in-flight decode committed to memory cache after InvalidateFile")
	}

	// Also verify watcher same-metadata replacement updates open detail view cleanly.
	a, tt := newTestApp(t)
	tt.Resize(1280, 800)
	sp := a.state.ActiveSpace()
	rel := "assets/watch-same.png"
	full := filepath.Join(sp.Root, cards.DirName, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	writeAppFile := func(b []byte) {
		padded := append(append([]byte(nil), b...), make([]byte, padSize-len(b))...)
		if err := os.WriteFile(full, padded, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(full, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	writeAppFile(red)
	c, _, err := cards.Save(sp.Root, cards.Card{SpaceID: sp.ID, Title: "Watch Detail", Kind: cards.KindMixed, Cover: rel, Body: "![img](" + rel + ")"})
	if err != nil {
		t.Fatal(err)
	}
	a.refreshCards()
	a.openCardInLibrary(c.ID, sp.ID)
	tt.Frame()

	writeAppFile(blue)
	a.filesChanged(sp.ID, []mygo.FileEvent{{Op: mygo.FileWrite, Path: cards.DirName + "/" + rel}})
	if _, _, ok := a.cardThumbMgr().LookupBest(full, cardDetailTier1024, mod.UnixNano(), int64(padSize)); ok {
		t.Fatal("watcher replacement with identical metadata did not invalidate detail cache")
	}
}

func TestCardV8HoverPrefetchTimerAndRemotePrivacy(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Resize(1280, 820)
	sp := a.state.ActiveSpace()
	assetsDir := filepath.Join(sp.Root, cards.DirName, "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	coverPath := filepath.Join(assetsDir, "hover-cover.png")
	if err := os.WriteFile(coverPath, encodeSolidPNG(t, 400, 300, color.RGBA{R: 100, G: 100, B: 200, A: 255}), 0o644); err != nil {
		t.Fatal(err)
	}
	bodyPath := filepath.Join(assetsDir, "hover-body.jpg")
	if err := os.WriteFile(bodyPath, encodeSolidJPEG(t, 1000, 800, color.RGBA{R: 30, G: 180, B: 90, A: 255}), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(bodyPath)
	if err != nil {
		t.Fatal(err)
	}

	c, _, err := cards.Save(sp.Root, cards.Card{
		SpaceID: sp.ID,
		Title:   "Hover Target",
		Kind:    cards.KindMixed,
		Cover:   "assets/hover-cover.png",
		Body:    "![cover](assets/hover-cover.png)\n\nBody with image\n\n![local](assets/hover-body.jpg)\n\n![remote](https://example.com/private.png)",
	})
	if err != nil {
		t.Fatal(err)
	}
	a.refreshCards()

	callbacks := make(chan func(), 64)
	a.search.async = true
	a.runAsync = func(fn func()) { callbacks <- fn }
	mgr := a.cardThumbMgr()

	// Mount a single tile inside a larger container so pointer can cleanly enter and leave it.
	hoverTester := ui.NewTester(func() {
		ui.Column().Style(style.Width(360), style.Height(360), style.Align(style.Start)).Children(func() {
			ui.Box().Style(style.Width(240)).Children(func() {
				a.libraryCardTile(ui.Current().Theme(), c, 240, false)
			})
			ui.Box().Key("hover-outside").Style(style.Width(240), style.Height(100))
		})
	}, 360, 360)
	hoverTester.Frame()

	r, ok := hoverTester.Find(c.Title)
	if !ok {
		t.Fatal("card tile not found")
	}
	center := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	outside := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H + 40}

	// Brief hover (<80ms) followed by leaving must NOT trigger hover prefetch.
	hoverTester.MoveTo(center)
	hoverTester.Advance(40 * time.Millisecond)
	hoverTester.MoveTo(outside)
	hoverTester.Advance(100 * time.Millisecond)
	mgr.Flush()
	if _, _, found := mgr.LookupBest(bodyPath, cardDetailTierMin, st.ModTime().UnixNano(), st.Size()); found {
		t.Fatal("transient hover <80ms should not prefetch body image")
	}

	// Sustained hover (>=80ms) prefetches local body image and never fetches remote URL.
	hoverTester.MoveTo(center)
	hoverTester.Advance(90 * time.Millisecond)
	mgr.Flush()
	if res, exact, found := mgr.LookupBest(bodyPath, cardDetailTierMin, st.ModTime().UnixNano(), st.Size()); !found || !exact || res.Bitmap == nil {
		t.Fatalf("sustained hover >=80ms did not warm detail body image: found=%v exact=%v bmp=%v", found, exact, res.Bitmap != nil)
	}
	a.remoteImages.mu.Lock()
	remoteFetched := a.remoteImages.loading["https://example.com/private.png"] || a.remoteImages.failed["https://example.com/private.png"]
	a.remoteImages.mu.Unlock()
	if remoteFetched {
		t.Fatal("hover prefetch violated remote privacy by fetching third-party URL")
	}
}
