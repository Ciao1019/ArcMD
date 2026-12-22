package app

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Ciao1019/ArcMD/internal/cards"
	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/Ciao1019/ArcMD/internal/wiki"
	"github.com/egoist/mygo/ui"
)

// Draft images stay in memory until Save chooses their final space. Only
// URLs still present in the edited Markdown are published.
type cardDraftAssets map[string][]byte

// Card attachments may be copied only from the source space, or from the
// source document's directory for a registered external file. Displaying a
// picture in the editor allows more paths than copying it into another space.
type cardAssetFile struct{ root, name string }

func locateCardAsset(sp *space.Space, docRel, url string) (cardAssetFile, error) {
	root, _, err := fileLocation(sp, docRel)
	if err != nil {
		return cardAssetFile{}, err
	}
	full, err := resolveSpaceImage(sp, docRel, url)
	if err != nil {
		return cardAssetFile{}, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return cardAssetFile{}, err
	}
	full, err = filepath.EvalSymlinks(full)
	if err != nil {
		return cardAssetFile{}, err
	}
	rel, err := filepath.Rel(root, full)
	if err != nil || !filepath.IsLocal(rel) {
		return cardAssetFile{}, vault.ErrOutside
	}
	return cardAssetFile{root, rel}, nil
}

func (file cardAssetFile) read(limit int64) ([]byte, error) {
	root, err := os.OpenRoot(file.root)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if limit > 0 {
		if data, _, ok := readRegularImageAt(root, file.name, limit); ok {
			return data, nil
		}
	}
	return nil, fmt.Errorf(i18n.T("附件无法读取或超过 %d MiB 的大小限制：%s"), maxLocalImageBytes>>20, filepath.Base(file.name))
}

func (file cardAssetFile) readImage(limit int64) ([]byte, error) {
	data, err := file.read(limit)
	if err == nil && !(isDisplayImageExt(file.name) && (strings.HasPrefix(http.DetectContentType(data), "image/") || looksLikeSVG(data))) {
		return nil, errors.New(i18n.T("图片路径无效，请重新选择图片。"))
	}
	return data, err
}

// Selection Markdown is relative to the source document. Stage actual image
// nodes, including HTML images emitted for resized or aligned illustrations.
func (assets *cardDraftAssets) stageSelectionImages(d *document, body string) (string, error) {
	if d == nil || d.space == nil {
		return body, nil
	}
	staged := map[string]string{}
	remaining := int64(maxLocalImageBytes)
	var firstErr error
	result, _ := mapCardImages(body, func(raw string) (string, error) {
		if dest, ok := staged[raw]; ok {
			return dest, nil
		}
		rel := unescapeImagePath(raw)
		if !isSafeRelativeImageRef(rel) || !isDisplayImageExt(rel) {
			return raw, nil
		}
		file, err := locateCardAsset(d.space, d.rel, raw)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			return raw, nil
		}
		data, err := file.readImage(remaining)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			return raw, nil
		}
		remaining -= int64(len(data))
		staged[raw] = assets.add(filepath.Base(file.name), data, body)
		return staged[raw], nil
	})
	return result, firstErr
}

func (assets *cardDraftAssets) add(filename string, data []byte, body string) string {
	if *assets == nil {
		*assets = make(cardDraftAssets)
	}
	name := assetName(filename)
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 1; ; i++ {
		url := "assets/" + escapeImagePath(name)
		if _, taken := (*assets)[url]; !taken && !strings.Contains(body, url) {
			(*assets)[url] = data
			return url
		}
		name = fmt.Sprintf("%s-%d%s", stem, i+1, ext)
	}
}

// Track only newly created files. Reused attachments can already be in use
// by another card and must survive a failed save or insertion.
type assetCopies []string

func (copies *assetCopies) write(root, dir, name string, data []byte) (string, error) {
	rel, made, _, err := publishCopy(root, dir, name, data, true)
	if made != "" {
		*copies = append(*copies, made)
	}
	return rel, err
}

func (copies assetCopies) rollback() {
	for _, file := range copies {
		_ = os.Remove(file)
	}
}

func (assets cardDraftAssets) publish(sp *space.Space, body string, copies *assetCopies) (string, map[string]string, error) {
	published := map[string]string{}
	out, err := mapCardImages(body, func(raw string) (string, error) {
		data, ok := assets[raw]
		if !ok {
			return raw, nil
		}
		if prev, done := published[raw]; done {
			return prev, nil
		}
		rel, err := copies.write(sp.Root, path.Join(cards.DirName, assetsDir), path.Base(raw), data)
		if err != nil {
			return raw, err
		}
		next := docRelativeURL(cards.DirName, rel)
		published[raw] = next
		return next, nil
	})
	return out, published, err
}

// Re-export only when a real image URL changes. Literal examples, unrelated
// Markdown and unmodified blocks keep their original spelling.
func mapCardImages(body string, change func(string) (string, error)) (string, error) {
	doc := editor.ImportMarkdown(body)
	var err error
	changed := false
	doc.MapImages(func(raw string) string {
		if err != nil {
			return raw
		}
		var next string
		next, err = change(raw)
		changed = changed || next != raw
		return next
	})
	if err != nil || !changed {
		return body, err
	}
	return editor.ExportMarkdown(doc), nil
}

func (a *App) cardBodyForDocument(c *cards.Card, target *document, copies *assetCopies) (string, error) {
	src := a.state.Get(c.SpaceID)
	if src == nil {
		return "", fmt.Errorf("%s", i18n.T("来源文档所在空间不可用"))
	}
	root, targetRel, err := fileLocation(target.space, target.rel)
	if err != nil {
		return "", err
	}
	dir := parentDir(targetRel)
	cover := c.Cover
	remapped := map[string]string{}
	body, err := mapCardImages(c.Body, func(raw string) (string, error) {
		if _, _, section := wiki.ParseSectionRef(raw); section {
			if wiki.IsCardEmbedRef(raw) {
				return raw, nil
			}
			return a.rebaseNoteSection(raw, src, c.RelPath, target.space, noteSectionMove{}), nil
		}
		if prior, ok := remapped[raw]; ok {
			return prior, nil
		}
		base, suffix, hasSuffix := strings.Cut(raw, "#")
		if !isSafeRelativeImageRef(unescapeImagePath(base)) {
			return raw, nil
		}
		decoded := unescapeImagePath(base)
		if !isDisplayImageExt(decoded) && !vault.IsDocument(decoded) {
			return raw, nil
		}
		file, err := locateCardAsset(src, c.RelPath, base)
		if err != nil {
			return "", err
		}
		rel := file.name
		if src != target.space {
			data, err := file.read(maxLocalImageBytes)
			if err != nil {
				return "", err
			}
			writeDir := path.Join(dir, assetsDir)
			if !target.space.IsExternal() && !cards.IsCardPath(targetRel) {
				writeDir = resolveDocAssetDest(target.space, dir, targetRel).writeDir
			}
			rel, err = copies.write(root, writeDir, escapeImagePath(filepath.Base(file.name)), data)
			if err != nil {
				return "", err
			}
		}
		url := docRelativeURL(dir, filepath.ToSlash(rel))
		if hasSuffix {
			url += "#" + suffix
		}
		remapped[raw] = url
		return url, nil
	})
	if next, ok := remapped[cover]; ok && err == nil {
		c.Cover = next
	}
	return body, err
}

type cardImageViewport struct {
	tiles        map[ui.Element]cardGridImage
	stripTiles   map[ui.Element]cardGridImage
	waiting      map[string]bool
	mounted      map[string]int
	editorKeep   map[*editor.Editor]map[string]bool
	editorURLs   map[*editor.Editor]map[string]string
	editorMounts map[*editor.Editor]int
	trimPending  bool
}

type cardGridImage struct {
	key  string
	clip ui.Rect
}

// Retained tiles can stay visible without painting on a selection change.
// Use the tile's current bounds, not the set of draws in the last frame.
func (v *cardImageViewport) visibleKeys() map[string]bool {
	keep := make(map[string]bool, len(v.tiles)+len(v.stripTiles))
	for el, tile := range v.tiles {
		if !el.Bounds().Intersect(tile.clip).Empty() {
			keep[tile.key] = true
		} else {
			delete(v.tiles, el)
		}
	}
	for el, tile := range v.stripTiles {
		if el.Bounds().Intersect(tile.clip).Empty() {
			delete(v.stripTiles, el)
		}
	}
	for _, keys := range v.editorKeep {
		for k := range keys {
			keep[k] = true
		}
	}
	return keep
}

func (a *App) scheduleCardHolderTrim(holder *document, ctx *ui.Context) {
	if holder == nil || holder.cardViewport == nil {
		return
	}
	v := holder.cardViewport
	if v.trimPending {
		return
	}
	if ctx == nil {
		holder.trimImages(v.visibleKeys())
		return
	}
	v.trimPending = true
	ctx.After(0, func() {
		v.trimPending = false
		if holder.closed.Load() {
			return
		}
		holder.trimImages(v.visibleKeys())
	})
}

// clearCardEditorKeep drops a card body editor's retained image keys from every
// card image holder so parked or closed editors cannot pin full-res bitmaps.
func (a *App) clearCardEditorKeep(ed *editor.Editor, ctx *ui.Context) {
	if ed == nil {
		return
	}
	for _, holder := range a.cardImgDocs {
		if holder == nil || holder.cardViewport == nil {
			continue
		}
		v := holder.cardViewport
		had := false
		if v.editorKeep != nil {
			if _, ok := v.editorKeep[ed]; ok {
				delete(v.editorKeep, ed)
				had = true
			}
		}
		if v.editorURLs != nil {
			delete(v.editorURLs, ed)
		}
		if v.editorMounts != nil {
			delete(v.editorMounts, ed)
		}
		if had {
			a.scheduleCardHolderTrim(holder, ctx)
		}
	}
}

// mountCardEditorKeep tracks a mounted card body editor so refreshes preserve
// its active viewport images while closing the detail panel trims them.
func (a *App) mountCardEditorKeep(c cards.Card, ed *editor.Editor) {
	if ed == nil {
		return
	}
	sp := a.state.Get(c.SpaceID)
	if sp == nil || sp.IsExternal() {
		return
	}
	rel := c.RelPath
	if rel == "" {
		rel = cards.DirName + "/_preview.md"
	}
	holder := a.ensureCardImageHolder(sp, rel)
	v := holder.cardViewport
	if v.editorMounts == nil {
		v.editorMounts = make(map[*editor.Editor]int)
	}
	v.editorMounts[ed]++
	ctx := ui.Current()
	ui.OnCleanup(func() {
		v.editorMounts[ed]--
		if v.editorMounts[ed] > 0 {
			return
		}
		ctx.After(0, func() {
			if holder.closed.Load() || v.editorMounts[ed] > 0 {
				return
			}
			delete(v.editorMounts, ed)
			delete(v.editorKeep, ed)
			delete(v.editorURLs, ed)
			holder.trimImages(v.visibleKeys())
		})
	})
}

func (a *App) trackCardEditorImageKey(c cards.Card, ed *editor.Editor, url string, markKeep bool) {
	if ed == nil || url == "" {
		return
	}
	holder, key, _, _, ok := a.resolveCardImageKey(c, url)
	if !ok || holder == nil || holder.cardViewport == nil || key == "" {
		return
	}
	v := holder.cardViewport
	if v.editorURLs == nil {
		v.editorURLs = make(map[*editor.Editor]map[string]string)
	}
	if v.editorURLs[ed] == nil {
		v.editorURLs[ed] = make(map[string]string)
	}
	v.editorURLs[ed][url] = key
	if markKeep {
		if v.editorKeep == nil {
			v.editorKeep = make(map[*editor.Editor]map[string]bool)
		}
		if v.editorKeep[ed] == nil {
			v.editorKeep[ed] = make(map[string]bool)
		}
		v.editorKeep[ed][key] = true
	}
}

func (a *App) trimCardEditorImages(c cards.Card, ed *editor.Editor, keepURLs map[string]bool, isStaged func(string) bool) []string {
	if ed == nil {
		return nil
	}
	holder := a.cardImgDocs[c.SpaceID]
	if holder == nil || holder.cardViewport == nil {
		return nil
	}
	v := holder.cardViewport
	if v.editorURLs == nil {
		v.editorURLs = make(map[*editor.Editor]map[string]string)
	}
	urlMap := v.editorURLs[ed]
	if urlMap == nil {
		urlMap = make(map[string]string)
		v.editorURLs[ed] = urlMap
	}
	keepKeys := make(map[string]bool, len(keepURLs))
	for u := range keepURLs {
		if isStaged != nil && isStaged(u) {
			continue
		}
		key, ok := urlMap[u]
		if !ok {
			_, resolvedKey, _, _, rok := a.resolveCardImageKey(c, u)
			if rok && resolvedKey != "" {
				key = resolvedKey
				urlMap[u] = key
			}
		}
		if key != "" {
			keepKeys[key] = true
		}
	}
	if v.editorKeep == nil {
		v.editorKeep = make(map[*editor.Editor]map[string]bool)
	}
	v.editorKeep[ed] = keepKeys
	evictedKeys := holder.trimImages(v.visibleKeys())
	if len(evictedKeys) == 0 {
		return nil
	}
	evictedSet := make(map[string]bool, len(evictedKeys))
	for _, k := range evictedKeys {
		evictedSet[k] = true
	}
	var evictedURLs []string
	for u, k := range urlMap {
		if evictedSet[k] && !keepURLs[u] {
			evictedURLs = append(evictedURLs, u)
		}
	}
	return evictedURLs
}

func (a *App) ensureCardImageHolder(sp *space.Space, rel string) *document {
	if a.cardImgDocs == nil {
		a.cardImgDocs = map[string]*document{}
	}
	holder, ok := a.cardImgDocs[sp.ID]
	if !ok || holder.space != sp {
		a.releaseNoteResource(holder)
		viewport := &cardImageViewport{
			tiles:      make(map[ui.Element]cardGridImage),
			stripTiles: make(map[ui.Element]cardGridImage),
			waiting:    make(map[string]bool),
		}
		holder = &document{cardViewport: viewport, space: sp, rel: rel, onImageChange: func(key string) {
			for el, tile := range viewport.tiles {
				if tile.key == key {
					el.Repaint()
				}
			}
			for el, tile := range viewport.stripTiles {
				if tile.key == key {
					el.Repaint()
				}
			}
			// A decode requested only by grid/strip tiles is complete after
			// their repaint. Don't remount the detail editor, filters or other tiles.
			if !viewport.waiting[key] {
				return
			}
			delete(viewport.waiting, key)
			if a.cardLightbox.IsOpen() {
				a.cardLightbox.InvalidateImage("", nil)
			}
			if a.cardUI.detailEd != nil && a.cardUI.detailEd.ImageViewerOpen() {
				a.cardUI.detailEd.InvalidateImage("")
			}
			if a.cardPicker.detailEd != nil && a.cardPicker.detailEd.ImageViewerOpen() {
				a.cardPicker.detailEd.InvalidateImage("")
			}
			// Keep the viewer mounted until its close callback flushes the detail.
			if a.isImageViewerActive() {
				a.cardImgDirty = true
				return
			}
			a.cardImageGen++
		}}
		a.cardImgDocs[sp.ID] = holder
	}
	return holder
}

// A detail or modal may outlive many grid paint frames. Keep its images
// through asynchronous decodes, even when their combined size exceeds the
// cache budget. Multiple views may display the same file.
func (a *App) mountedCardImage(c cards.Card, url string) editor.ImageResource {
	var key string
	res := a.loadCardImage(c, url, true, &key)
	if key == "" {
		return res
	}
	holder := a.cardImgDocs[c.SpaceID]
	if holder == nil || holder.cardViewport == nil {
		return res
	}
	v := holder.cardViewport
	if v.mounted == nil {
		v.mounted = make(map[string]int)
	}
	v.mounted[key]++
	ctx := ui.Current()
	ui.OnCleanup(func() {
		v.mounted[key]--
		if v.mounted[key] == 0 {
			delete(v.mounted, key)
		}
		// A refresh unmounts the old view before mounting its replacement.
		// Trim once after the new view has reclaimed its images.
		a.scheduleCardHolderTrim(holder, ctx)
	})
	return res
}

// Keep only the cache key in each tile. Painting an offscreen tile must
// neither start a decode nor keep an evicted bitmap alive in a draw closure.
func (a *App) gridCover(c cards.Card, el ui.Element) func(*ui.Painter, ui.Rect) *ui.Bitmap {
	var key string
	var viewport *cardImageViewport
	ui.OnCleanup(func() {
		if viewport != nil {
			delete(viewport.tiles, el)
		}
	})
	return func(p *ui.Painter, r ui.Rect) *ui.Bitmap {
		clip := p.Visible()
		if clip.Intersect(r).Empty() {
			if viewport != nil {
				delete(viewport.tiles, el)
			}
			return nil
		}
		holder := a.cardImgDocs[c.SpaceID]
		var res editor.ImageResource
		if holder != nil {
			if flag := holder.imgCache[key].thumbDropped; flag != nil && flag.Load() {
				delete(holder.imgCache, key)
			}
		}
		if holder == nil || key == "" || holder.imgCache[key].full == "" {
			res = a.cardThumbResource(c, c.CoverImage, cardThumbGridSide, cardThumbPriVisible, &key)
			holder = a.cardImgDocs[c.SpaceID]
		} else {
			res = holder.imgCache[key].resource
		}
		if holder != nil && key != "" {
			viewport = holder.cardViewport
			viewport.tiles[el] = cardGridImage{key, clip}
			if res.Loading && holder.imgCache[key].full == "" {
				p.RepaintAfter(time.Second / 30)
			}
		}
		return res.Bitmap
	}
}

// cardStripCover renders a compact poster thumbnail for a cover switcher strip
// item on demand without pinning full-resolution bitmaps in holder.mounted.
func (a *App) cardStripCover(c cards.Card, url string, draft *cardDraftAssets, el ui.Element) func(*ui.Painter, ui.Rect) *ui.Bitmap {
	var key string
	var viewport *cardImageViewport
	var draftBmp *ui.Bitmap
	var draftLen int
	var stripRequested *atomic.Bool
	var unmounted atomic.Bool
	ui.OnCleanup(func() {
		unmounted.Store(true)
		if viewport != nil {
			delete(viewport.stripTiles, el)
		}
	})
	return func(p *ui.Painter, r ui.Rect) *ui.Bitmap {
		clip := p.Visible()
		if clip.Intersect(r).Empty() {
			if viewport != nil {
				delete(viewport.stripTiles, el)
			}
			return nil
		}
		if draft != nil {
			if data, staged := (*draft)[url]; staged {
				if draftBmp == nil || draftLen != len(data) {
					draftLen = len(data)
					if bmp, err := editor.DecodeThumbnail(data, cardThumbStripSide); err == nil {
						draftBmp = bmp
					} else {
						draftBmp = decodeImageBytes(data, true).Bitmap
					}
				}
				return draftBmp
			}
		}
		if url == "" {
			return nil
		}
		sp := a.state.Get(c.SpaceID)
		if sp == nil || sp.IsExternal() {
			return nil
		}
		rel := c.RelPath
		if rel == "" {
			rel = cards.DirName + "/_preview.md"
		}
		holder := a.ensureCardImageHolder(sp, rel)
		viewport = holder.cardViewport

		var full string
		local := true
		if isRemoteImageURL(url) {
			key = url
			local = false
			if ent, ok := holder.imgCache[key]; ok && ent.full != "" {
				viewport.stripTiles[el] = cardGridImage{key, clip}
				return ent.resource.Bitmap
			}
			full = a.remoteImageCachePath(url)
			if full == "" {
				return nil
			}
		} else {
			var err error
			full, err = resolveDisplayImage(sp, rel, url)
			if err != nil {
				return nil
			}
			key = full
		}
		viewport.stripTiles[el] = cardGridImage{key, clip}

		info, err := os.Stat(full)
		if err != nil || !info.Mode().IsRegular() || info.Size() > maxLocalImageBytes {
			return nil
		}
		modNano, size := info.ModTime().UnixNano(), info.Size()
		// Reuse any fresh resident full/grid bitmap or coalesce with an
		// already-inflight decode on holder without starting a duplicate job.
		if ent, ok := holder.imgCache[key]; ok && ent.full == full && ent.modNano == modNano && ent.size == size {
			if ent.resource.Bitmap != nil || (ent.loading && (ent.thumbDropped == nil || !ent.thumbDropped.Load())) {
				return ent.resource.Bitmap
			}
		}

		mgr := a.cardThumbMgr()
		if res, ok := mgr.Lookup(full, cardThumbStripSide, modNano, size); ok {
			return res.Bitmap
		}
		post := a.asyncPost()
		if post == nil {
			res := mgr.DecodeSync(full, local, cardThumbStripSide, modNano, size)
			return res.Bitmap
		}
		if stripRequested == nil || stripRequested.Load() {
			stripRequested = new(atomic.Bool)
			if !mgr.Enqueue(cardThumbRequest{
				dropped:     stripRequested,
				full:        full,
				local:       local,
				maxSide:     cardThumbStripSide,
				modNano:     modNano,
				size:        size,
				priority:    cardThumbPriStrip,
				viewportGen: mgr.CurrentViewportGen(),
				isStale:     func() bool { return unmounted.Load() || holder.closed.Load() },
				onDone: func(editor.ImageResource) {
					post(func() {
						stripRequested = nil
						if !unmounted.Load() && !holder.closed.Load() {
							el.Repaint()
						}
					})
				},
			}) {
				stripRequested = nil
				p.RepaintAfter(time.Second / 30)
			}
		}
		return nil
	}
}

// cardCoverImage loads a card's cover image as a bounded poster thumbnail
// through the on-demand card thumbnail pipeline.
func (a *App) cardCoverImage(c cards.Card) editor.ImageResource {
	return a.cardThumbResource(c, c.CoverImage, cardThumbGridSide, cardThumbPriVisible, nil)
}

func (a *App) cardThumbResource(c cards.Card, url string, maxSide int, pri cardThumbPriority, cacheKey *string) editor.ImageResource {
	if url == "" {
		return editor.ImageResource{}
	}
	sp := a.state.Get(c.SpaceID)
	if sp == nil || sp.IsExternal() {
		return editor.ImageResource{}
	}
	rel := c.RelPath
	if rel == "" {
		rel = cards.DirName + "/_preview.md"
	}
	holder := a.ensureCardImageHolder(sp, rel)

	var full, key string
	local := true
	if isRemoteImageURL(url) {
		key = url
		local = false
		if cacheKey != nil {
			*cacheKey = key
		}
		// Scrolling the library, searching or editing a draft must never send
		// a request to a third-party image host. Only use an already-cached file.
		full = a.remoteImageCachePath(url)
		if full == "" {
			return editor.ImageResource{Problem: editor.ImageRemote}
		}
		info, err := os.Stat(full)
		if err != nil || !info.Mode().IsRegular() {
			return editor.ImageResource{Problem: editor.ImageRemote}
		}
	} else {
		var err error
		full, err = resolveDisplayImage(sp, rel, url)
		if err != nil {
			return editor.ImageResource{Problem: editor.ImageInvalid}
		}
		key = full
		if cacheKey != nil {
			*cacheKey = key
		}
	}

	info, err := os.Stat(full)
	if err != nil {
		if !local {
			return editor.ImageResource{Problem: editor.ImageRemote}
		}
		problem := editor.ImageUnreadable
		if errors.Is(err, os.ErrNotExist) {
			problem = editor.ImageMissing
		}
		return editor.ImageResource{Problem: problem, Local: true}
	}
	if !info.Mode().IsRegular() || info.Size() > maxLocalImageBytes {
		if !local {
			return editor.ImageResource{Problem: editor.ImageRemote}
		}
		return editor.ImageResource{Problem: editor.ImageUnreadable, Local: true}
	}

	modNano, size := info.ModTime().UnixNano(), info.Size()
	if holder.imgCache == nil {
		holder.imgCache = make(map[string]cachedImage)
	}
	if ent, ok := holder.imgCache[key]; ok && ent.full == full && ent.modNano == modNano && ent.size == size {
		if (ent.thumbDropped == nil || !ent.thumbDropped.Load()) && (ent.thumbSide == 0 || ent.thumbSide >= maxSide) {
			ent.lastUsed = holder.imgClock
			holder.imgCache[key] = ent
			res := ent.resource
			res.Local = local
			return res
		}
	}

	mgr := a.cardThumbMgr()
	if res, ok := mgr.Lookup(full, maxSide, modNano, size); ok {
		res.Local = local
		holder.imgCache[key] = cachedImage{
			full:      full,
			modNano:   modNano,
			size:      size,
			thumbSide: maxSide,
			lastUsed:  holder.imgClock,
			resource:  res,
		}
		holder.trimCardImages(key)
		return res
	}

	post := a.asyncPost()
	if post == nil {
		res := mgr.DecodeSync(full, local, maxSide, modNano, size)
		res.Local = local
		holder.imgCache[key] = cachedImage{
			full:      full,
			modNano:   modNano,
			size:      size,
			thumbSide: maxSide,
			lastUsed:  holder.imgClock,
			resource:  res,
		}
		holder.trimCardImages(key)
		return res
	}

	w, h := holder.probeLocalImageDims(full, modNano, size)
	var fallbackBmp *ui.Bitmap
	if fb, ok := mgr.LookupFallback(full, modNano, size); ok {
		fallbackBmp = fb.Bitmap
	}
	placeholder := editor.ImageResource{
		Bitmap:  fallbackBmp,
		Width:   w,
		Height:  h,
		Loading: true,
		Local:   local,
	}
	request := new(byte)
	dropped := new(atomic.Bool)
	holder.imgCache[key] = cachedImage{
		thumbDropped: dropped,
		full:         full,
		request:      request,
		modNano:      modNano,
		size:         size,
		thumbSide:    maxSide,
		loading:      true,
		lastUsed:     holder.imgClock,
		resource:     placeholder,
	}
	if !mgr.Enqueue(cardThumbRequest{
		dropped:     dropped,
		full:        full,
		local:       local,
		maxSide:     maxSide,
		modNano:     modNano,
		size:        size,
		priority:    pri,
		viewportGen: mgr.CurrentViewportGen(),
		isStale:     func() bool { return holder.closed.Load() },
		onDone: func(decoded editor.ImageResource) {
			post(func() {
				if holder.closed.Load() || holder.imgCache[key].request != request {
					return
				}
				decoded.Local = local
				if decoded.HasVisual() {
					decoded.LoadedAt = time.Now()
				}
				holder.imgCache[key] = cachedImage{
					full:      full,
					modNano:   modNano,
					size:      size,
					thumbSide: maxSide,
					lastUsed:  holder.imgClock,
					resource:  decoded,
				}
				holder.trimCardImages(key)
				holder.invalidateImage(key)
			})
		},
	}) {
		delete(holder.imgCache, key)
	}
	return placeholder
}

// prefetchCardCovers warms near-viewport local poster thumbnails in the
// background at low priority without triggering UI repaints or remote fetches.
func (a *App) prefetchCardCovers(items []cards.Card, viewportGen uint64) {
	if a.asyncPost() == nil || len(items) == 0 {
		return
	}
	var batch []cardPrefetchSource
	for _, c := range items {
		if len(batch) >= cardThumbMaxQueuedPrefetch {
			break
		}
		if c.CoverImage == "" || isRemoteImageURL(c.CoverImage) {
			continue
		}
		sp := a.state.Get(c.SpaceID)
		if sp == nil || sp.IsExternal() {
			continue
		}
		rel := c.RelPath
		if rel == "" {
			rel = cards.DirName + "/_preview.md"
		}
		batch = append(batch, cardPrefetchSource{sp.Root, rel, c.CoverImage, viewportGen})
	}
	if len(batch) > 0 {
		a.cardThumbMgr().prefetch(batch)
	}
}

type cardPrefetchSource struct {
	root, rel, url string
	gen            uint64
}

// Keep at most one metadata worker and only the latest viewport. Never
// walk a space looking for an offscreen attachment with a missing path.
func (m *cardThumbManager) prefetch(batch []cardPrefetchSource) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	m.pending = batch
	if m.probing {
		return
	}
	m.probing = true
	go func() {
		for {
			m.mu.Lock()
			if m.closed || len(m.pending) == 0 {
				m.probing = false
				m.cond.Broadcast()
				m.mu.Unlock()
				return
			}
			src := m.pending[0]
			m.pending = m.pending[1:]
			m.mu.Unlock()
			if src.gen != m.CurrentViewportGen() {
				continue
			}
			full, err := localImageFile(src.root, src.rel, src.url)
			if err != nil {
				continue
			}
			info, err := os.Stat(full)
			if err != nil || !info.Mode().IsRegular() || info.Size() > maxLocalImageBytes {
				continue
			}
			m.Enqueue(cardThumbRequest{full: full, local: true, maxSide: cardThumbGridSide, modNano: info.ModTime().UnixNano(), size: info.Size(), priority: cardThumbPriPrefetch, viewportGen: src.gen})
		}
	}()
}

func (a *App) cardImageResource(c cards.Card, url string, allowRemote bool) editor.ImageResource {
	return a.loadCardImage(c, url, allowRemote, nil)
}

func (a *App) resolveCardImageKey(c cards.Card, url string) (holder *document, key, full string, remote bool, ok bool) {
	if url == "" {
		return nil, "", "", false, false
	}
	sp := a.state.Get(c.SpaceID)
	if sp == nil || sp.IsExternal() {
		return nil, "", "", false, false
	}
	rel := c.RelPath
	if rel == "" {
		rel = cards.DirName + "/_preview.md"
	}
	holder = a.ensureCardImageHolder(sp, rel)
	if isRemoteImageURL(url) {
		return holder, url, a.remoteImageCachePath(url), true, true
	}
	resolved, err := resolveDisplayImage(sp, rel, url)
	if err != nil {
		return holder, "", "", false, false
	}
	return holder, resolved, resolved, false, true
}

func (a *App) probeCardImage(c cards.Card, url string, allowRemote bool) editor.ImageResource {
	if url == "" {
		return editor.ImageResource{}
	}
	sp := a.state.Get(c.SpaceID)
	if sp == nil || sp.IsExternal() {
		return editor.ImageResource{}
	}
	rel := c.RelPath
	if rel == "" {
		rel = cards.DirName + "/_preview.md"
	}
	holder := a.ensureCardImageHolder(sp, rel)
	if isRemoteImageURL(url) {
		if full := a.remoteImageCachePath(url); full != "" {
			if info, err := os.Stat(full); err == nil && info.Mode().IsRegular() {
				out := holder.probeImageFrom(full, url)
				out.Local = false
				return out
			}
		}
		if !allowRemote {
			return editor.ImageResource{Problem: editor.ImageRemote}
		}
		a.remoteImages.mu.Lock()
		failed := a.remoteImages.failed[url]
		loading := a.remoteImages.loading[url]
		a.remoteImages.mu.Unlock()
		if failed || a.asyncPost() == nil {
			return editor.ImageResource{Problem: editor.ImageRemote}
		}
		if loading {
			return editor.ImageResource{Loading: true}
		}
		return editor.ImageResource{Deferred: true}
	}
	full, err := resolveDisplayImage(sp, rel, url)
	if err != nil {
		return editor.ImageResource{Problem: editor.ImageInvalid}
	}
	return holder.probeImageFrom(full, full)
}

func (a *App) loadCardImage(c cards.Card, url string, allowRemote bool, cacheKey *string) editor.ImageResource {
	if url == "" {
		return editor.ImageResource{}
	}
	sp := a.state.Get(c.SpaceID)
	if sp == nil || sp.IsExternal() {
		return editor.ImageResource{}
	}
	rel := c.RelPath
	if rel == "" {
		rel = cards.DirName + "/_preview.md"
	}
	// Share decoded files, but resolve each reference against its own card.
	// A per-document attachment directory can give the same URL different images.
	holder := a.ensureCardImageHolder(sp, rel)
	if isRemoteImageURL(url) {
		if cacheKey != nil {
			*cacheKey = url
		}
		if allowRemote {
			res := a.remoteImageResource(holder, url)
			if res.Loading {
				holder.cardViewport.waiting[url] = true
			}
			return res
		}
		// Scrolling the library, searching or editing a draft should not send
		// a request to a third-party image host. An open detail can fetch it.
		full := a.remoteImageCachePath(url)
		if info, err := os.Stat(full); err == nil && info.Mode().IsRegular() {
			res := holder.imageResourceFrom(full, url, a.asyncPost())
			res.Local = false
			return res
		}
		return editor.ImageResource{Problem: editor.ImageRemote}
	}
	full, err := resolveDisplayImage(sp, rel, url)
	if err != nil {
		return editor.ImageResource{Problem: editor.ImageInvalid}
	}
	if cacheKey != nil {
		*cacheKey = full
	}
	var fallback editor.ImageResource
	if info, stErr := os.Stat(full); stErr == nil && info.Mode().IsRegular() {
		if fb, ok := a.cardThumbMgr().LookupFallback(full, info.ModTime().UnixNano(), info.Size()); ok {
			fallback = fb
		}
	}
	res := holder.imageResourceFromFallback(full, full, a.asyncPost(), fallback)
	if allowRemote && res.Loading {
		holder.cardViewport.waiting[full] = true
	}
	return res
}

// flushPendingCardImages applies any card image refresh that was deferred while
// an image viewer was open, ensuring card tiles always show freshly decoded or
// overwritten bitmaps as soon as the viewer closes.
func (a *App) flushPendingCardImages() {
	if !a.cardImgDirty {
		return
	}
	a.cardImgDirty = false
	a.cardGen++
	a.modelChanged()
}
