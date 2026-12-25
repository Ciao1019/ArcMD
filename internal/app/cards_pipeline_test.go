package app

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/cards"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestCardVirtualMount(t *testing.T) {
	for _, n := range []int{100, 1000, 5000} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			a, _ := newTestApp(t)
			id := a.state.ActiveSpace().ID
			cs := make([]cards.Card, n)
			for i := range cs {
				kind := cards.KindMixed
				if i%3 != 0 {
					kind = cards.KindImage
				}
				cs[i] = cards.Card{ID: fmt.Sprint(i), Title: fmt.Sprintf("Acceptance %d", i), Kind: kind, SpaceID: id, Body: "Hello **ArcMD**"}
			}
			runtime.GC()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			start := time.Now()
			tt := ui.NewTester(func() {
				ui.ScrollView().TrackScroll(a.cardUI.scroll.Track()).Style(style.Height(720), style.Overflow(style.Scroll)).Children(func() {
					a.libraryCardsMasonry(ui.Current().Theme(), cs, 4, 228)
				})
			}, 980, 720)
			tt.Frame()
			elapsed := time.Since(start)
			runtime.ReadMemStats(&after)
			t.Logf("mount %d cards in %s, alloc %.1f MiB", n, elapsed, float64(after.TotalAlloc-before.TotalAlloc)/(1<<20))
			if _, ok := tt.Find("Acceptance 0"); !ok {
				t.Fatal("missing first card")
			}
			if _, ok := tt.Find(fmt.Sprintf("Acceptance %d", n-1)); ok {
				t.Fatal("mounted offscreen card")
			}
			a.cardUI.scroll.Track().ScrollTo(0, 10000000)
			settle(tt)
			if _, ok := tt.Find(fmt.Sprintf("Acceptance %d", n-1)); !ok {
				t.Fatal("missing last card")
			}
			a.cardUI.scroll.Track().ScrollTo(0, 0)
			settle(tt)
			if _, ok := tt.Find("Acceptance 0"); !ok {
				t.Fatal("missing first card on return")
			}
		})
	}
}

func TestCardPosterDiskReuse(t *testing.T) {
	dir := t.TempDir()
	cache := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 2400, 1500))
	for i := range img.Pix {
		img.Pix[i] = byte((i / 80) ^ (i / 34000) ^ (i / 7))
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	var requests []cardThumbRequest
	for i := range 12 {
		file := filepath.Join(dir, fmt.Sprintf("%d.jpg", i))
		if err := os.WriteFile(file, b.Bytes(), 0644); err != nil {
			t.Fatal(err)
		}
		stat, err := os.Stat(file)
		if err != nil {
			t.Fatal(err)
		}
		requests = append(requests, cardThumbRequest{full: file, local: true, maxSide: cardThumbGridSide, priority: cardThumbPriVisible, modNano: stat.ModTime().UnixNano(), size: stat.Size()})
	}
	for round := range 2 {
		m := newCardThumbManager(cache)
		start := time.Now()
		for _, r := range requests {
			if !m.Enqueue(r) {
				t.Fatal("not scheduled")
			}
		}
		m.Flush()
		elapsed := time.Since(start)
		var pixels int64
		for _, r := range requests {
			res, ok := m.Lookup(r.full, r.maxSide, r.modNano, r.size)
			if !ok || res.Bitmap == nil || res.Width != 2400 || res.Height != 1500 {
				t.Fatal("missing or incorrect dimensions", r.full)
			}
			w, h := res.Bitmap.Size()
			if w != 512 || h != 320 {
				t.Fatalf("wrong output %dx%d", w, h)
			}
			pixels += int64(w * h * 4)
			original, err := os.ReadFile(r.full)
			if err != nil || !bytes.Equal(original, b.Bytes()) {
				t.Fatal("changed original")
			}
		}
		t.Logf("round %d elapsed %v pixels %.2f MiB disk hits %d", round, elapsed, float64(pixels)/(1<<20), m.stats.diskHits)
		if round == 1 && m.stats.diskHits != 12 {
			t.Fatal("disk cache not reused")
		}
		m.Close()
	}
}

func TestCardVirtualAlbumScroll(t *testing.T) {
	a, _ := newTestApp(t)
	id := a.state.ActiveSpace().ID
	cs := make([]cards.Card, 2000)
	for i := range cs {
		cs[i] = cards.Card{ID: fmt.Sprint(i), Title: fmt.Sprintf("Photo %d", i), Kind: cards.KindImage, Tags: []string{fmt.Sprintf("Group %04d", i/40)}, SpaceID: id}
	}
	tt := ui.NewTester(func() {
		ui.ScrollView().TrackScroll(a.cardUI.scroll.Track()).Style(style.Height(720), style.Overflow(style.Scroll)).Children(func() {
			a.libraryCardsAlbum(ui.Current().Theme(), cs, 4)
		})
	}, 980, 720)
	settle(tt)
	for _, step := range []struct {
		f    float32
		near int
	}{{0, 0}, {0.5, 1000}, {1, 1999}, {0, 0}} {
		a.cardUI.scroll.Track().ScrollTo(0, step.f*a.cardUI.scroll.MaxY())
		settle(tt)
		found := false
		for i := max(0, step.near-12); i <= min(1999, step.near+12); i++ {
			name := fmt.Sprintf("Photo %d", i)
			if r, ok := tt.Find(name); ok && r.Y > 0 && r.Y+r.H < 720 {
				if err := tt.Click(name); err != nil {
					t.Fatal(err)
				}
				if a.cardUI.selectedID != fmt.Sprint(i) {
					t.Fatal("wrong selected ID", i, a.cardUI.selectedID)
				}
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("gap near %d, offset %.1f / %.1f", step.near, a.cardUI.scroll.Y(), a.cardUI.scroll.MaxY())
		}
	}
}

func TestCardCoverSameMetadataReplacement(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Resize(1600, 900)
	sp := a.state.ActiveSpace()
	u := "assets/cover.png"
	full := filepath.Join(sp.Root, cards.DirName, u)
	if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
		t.Fatal(err)
	}
	red, blue := color.RGBA{R: 230, A: 255}, color.RGBA{B: 230, A: 255}
	x, y := encodeSolidPNG(t, 1280, 800, red), encodeSolidPNG(t, 1280, 800, blue)
	size := max(len(x), len(y))
	write := func(b []byte) {
		if err := os.WriteFile(full, append(b, make([]byte, size-len(b))...), 0644); err != nil {
			t.Fatal(err)
		}
		now := time.Unix(1700000000, 0)
		if err := os.Chtimes(full, now, now); err != nil {
			t.Fatal(err)
		}
	}
	write(x)
	c, _, err := cards.Save(sp.Root, cards.Card{SpaceID: sp.ID, Title: "File edit", Kind: cards.KindImage, Cover: u, Body: "![a](" + u + ")"})
	if err != nil {
		t.Fatal(err)
	}
	a.openCardsLibrary()
	callbacks := make(chan func(), 128)
	a.runAsync = func(fn func()) { callbacks <- fn }
	a.search.async = true
	waitFor := func(want color.RGBA) {
		t.Helper()
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		var got color.RGBA
		for {
			settle(tt)
			r, ok := tt.Find(c.Title)
			if ok {
				got = tt.Image().RGBAAt(int(r.X+r.W/2), int(r.Y+r.H/2))
				if want.R > 200 && got.R > 200 && got.B < 20 || want.B > 200 && got.B > 200 && got.R < 20 {
					return
				}
			}
			select {
			case f := <-callbacks:
				f()
			case <-timer.C:
				t.Fatalf("wanted %v got %v, title found %v, labels %s", want, got, ok, strings.Join(tt.Texts(), " "))
			}
		}
	}
	waitFor(red)
	write(y)
	a.filesChanged(sp.ID, []mygo.FileEvent{{Op: mygo.FileWrite, Path: cards.DirName + "/" + u}})
	waitFor(blue)
}

func TestCardPosterCancelRetry(t *testing.T) {
	a, _ := newTestApp(t)
	sp := a.state.ActiveSpace()
	dir := filepath.Join(sp.Root, cards.DirName)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	img := encodeSolidPNG(t, 60, 80, color.RGBA{R: 230, A: 255})
	for _, file := range []string{"a.png", "b.png"} {
		if err := os.WriteFile(filepath.Join(dir, file), img, 0644); err != nil {
			t.Fatal(err)
		}
	}
	m := a.cardThumbMgr()
	m.maxWorkers = 1
	entered, release := make(chan struct{}), make(chan struct{})
	m.beforeDecode = func(full string, _ cardThumbPriority) {
		if filepath.Base(full) == "a.png" {
			close(entered)
			<-release
		}
	}
	callbacks := make(chan func(), 8)
	a.search.async = true
	a.runAsync = func(fn func()) { callbacks <- fn }
	c := cards.Card{SpaceID: sp.ID, CoverImage: "a.png"}
	a.cardCoverImage(c)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("worker not started")
	}
	c.CoverImage = "b.png"
	a.cardCoverImage(c)
	var dropped atomic.Bool
	info, _ := os.Stat(filepath.Join(dir, "b.png"))
	m.Enqueue(cardThumbRequest{full: filepath.Join(dir, "b.png"), maxSide: cardThumbGridSide, local: true, size: info.Size(), modNano: info.ModTime().UnixNano(), priority: cardThumbPriVisible, dropped: &dropped})
	m.CancelStale(m.NextViewportGen(), true)
	a.cardCoverImage(c)
	close(release)
	m.Flush()
	close(callbacks)
	for fn := range callbacks {
		fn()
	}
	if !dropped.Load() || m.stats.coalesced != 1 || m.stats.decodes != 2 {
		t.Fatalf("unexpected job lifecycle %+v", m.stats)
	}
	if r := a.cardCoverImage(c); r.Loading || r.Bitmap == nil {
		t.Fatal("cancelled request left a permanent placeholder")
	}
}

func TestCardIndexSaveDuringRefresh(t *testing.T) {
	a, _ := newTestApp(t)
	sp := a.state.ActiveSpace()
	saved, _, err := cards.Save(sp.Root, cards.Card{SpaceID: sp.ID, Title: "one", Body: "before"})
	if err != nil {
		t.Fatal(err)
	}
	a.refreshCards()
	before := a.cardIndex
	callbacks := make(chan func(), 2)
	a.search.async = true
	a.runAsync = func(fn func()) { callbacks <- fn }
	next := func() func() {
		t.Helper()
		select {
		case fn := <-callbacks:
			return fn
		case <-time.After(5 * time.Second):
			t.Fatal("scan timed out")
			return nil
		}
	}
	a.refreshCards()
	stale := next()
	saved.Body = "after"
	saved, old, err := cards.Save(sp.Root, saved)
	if err != nil {
		t.Fatal(err)
	}
	a.recordSavedCard(sp, saved, old)
	stale()
	verify := func(ix *cards.Index, want string) {
		t.Helper()
		c, ok := ix.FindByRel(sp.ID, saved.RelPath)
		if !ok || strings.TrimSpace(c.Body) != want {
			t.Fatalf("got %q, want %q", c.Body, want)
		}
	}
	verify(before, "before")
	verify(a.cardIndex, "after")
	next()()
	verify(a.cardIndex, "after")
	disk, err := cards.LoadCache(a.cardIndexCachePath(), a.cardSpaceRefs())
	if err != nil {
		t.Fatal(err)
	}
	verify(disk, "after")
}

func TestCardBrokenStripRecoversOnReplacement(t *testing.T) {
	file := filepath.Join(t.TempDir(), "cover.png")
	good := encodeSolidPNG(t, 320, 240, color.RGBA{B: 255, A: 255})
	mod := time.Unix(1700000000, 0)
	write := func(data []byte) {
		t.Helper()
		if err := os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(file, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	write(make([]byte, len(good)))
	m := newCardThumbManager(t.TempDir())
	defer m.Close()
	req := cardThumbRequest{full: file, local: true, maxSide: cardThumbStripSide, modNano: mod.UnixNano(), size: int64(len(good)), priority: cardThumbPriStrip}
	if !m.Enqueue(req) {
		t.Fatal("strip rejected")
	}
	m.Flush()
	if res, ok := m.Lookup(file, req.maxSide, req.modNano, req.size); !ok || res.Bitmap != nil {
		t.Fatal("missing failure cache")
	}
	write(good)
	m.InvalidateFile(file)
	if !m.Enqueue(req) {
		t.Fatal("replacement rejected")
	}
	m.Flush()
	if res, ok := m.Lookup(file, req.maxSide, req.modNano, req.size); !ok || res.Bitmap == nil {
		t.Fatal("replacement hidden by stale failure")
	}
}

func BenchmarkCardMasonryLayout(b *testing.B) {
	items := make([]cards.Card, 5000)
	for i := range items {
		items[i].Kind = cards.KindImage
	}
	b.ReportAllocs()
	for b.Loop() {
		layout := buildCardMasonryLayout(items, 4)
		_ = layout.columns[0].visibleSpan(12000, 13000)
	}
}

// A very large JPEG used to be expanded twice, with no persistent poster.
func TestCardLargePhotoWarmsDiskWithoutPromotingPrefetch(t *testing.T) {
	root := t.TempDir()
	full := filepath.Join(root, "large.jpg")
	f, err := os.Create(full)
	if err != nil {
		t.Fatal(err)
	}
	if err = jpeg.Encode(f, image.NewGray(image.Rect(0, 0, 5200, 4000)), nil); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(full)
	if err != nil {
		t.Fatal(err)
	}
	req := cardThumbRequest{full: full, local: true, cardKey: "hover", priority: cardThumbPriHover, maxSide: cardDetailTier1024, modNano: st.ModTime().UnixNano(), size: st.Size()}
	for i := range 2 {
		m := newCardThumbManager(root)
		m.TouchDetailCard("reader", nil)
		if !m.Enqueue(req) {
			t.Fatal("rejected hover request")
		}
		m.Flush()
		res, exact, ok := m.LookupBest(full, req.maxSide, req.modNano, req.size)
		if !ok || !exact || res.Bitmap == nil || res.Width != 5200 || res.Height != 4000 {
			t.Fatal("bad large photo preview")
		}
		if w, _ := res.Bitmap.Size(); w != req.maxSide {
			t.Fatalf("unexpected bitmap width %v", w)
		}
		// A cache hit on a speculative request must not promote it either.
		if !m.Enqueue(req) {
			t.Fatal("cache hit rejected")
		}
		m.Flush()
		if len(m.recentCards) != 1 || m.recentCards[0].cardKey != "reader" {
			t.Fatal("prefetch polluted recent history")
		}
		if i == 1 && m.stats.diskHits != 1 {
			t.Fatal("large poster decoded again after restart")
		}
		m.Close()
	}
}

func TestCardDetailCacheReadBeforeDelivery(t *testing.T) {
	a, c := newCardImageFixture(t, "![cover](assets/repeated.png)")
	ch := make(chan func(), 4)
	a.search.async = true
	a.runAsync = func(f func()) { ch <- f }
	var key string
	first := a.loadCardDetailImage(c, repeatedImageSrc, cardDetailTierMin, true, &key)
	if !first.Loading {
		t.Fatal("expected cold load")
	}
	holder := a.cardImgDocs[c.SpaceID]
	pending := holder.imgCache[key].request
	a.cardThumbMgr().Flush()
	// Simulate a layout pass between the worker publishing a cache entry and
	// the window processing its completion. The strip still needs its repaint.
	hit := a.loadCardDetailImage(c, repeatedImageSrc, cardDetailTierMin, true, nil)
	if hit.Bitmap == nil || hit.Loading || pending == nil || holder.imgCache[key].request != pending {
		t.Fatal("shared cache read hid the pending repaint")
	}
	select {
	case f := <-ch:
		f()
	default:
		t.Fatal("missing completion")
	}
	if ent := holder.imgCache[key]; ent.loading || ent.resource.Bitmap != hit.Bitmap || ent.request != nil {
		t.Fatal("detail image was not delivered")
	}
}
