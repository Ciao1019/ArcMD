package app

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/Ciao1019/ArcMD/internal/history"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/vault"
)

// cloneSpaceForSave copies the mutable external-space maps so background
// saves and exports read a stable snapshot of a document's space.
func cloneSpaceForSave(sp *space.Space) space.Space {
	if sp == nil {
		return space.Space{}
	}
	clone := *sp
	if sp.ExternalFiles != nil {
		clone.ExternalFiles = maps.Clone(sp.ExternalFiles)
	}
	if sp.ExternalDirs != nil {
		clone.ExternalDirs = maps.Clone(sp.ExternalDirs)
	}
	return clone
}

// ensureExternalFiles makes the manifest writable before recording entries.
// A space with no documents omits the map in spaces.json, so a reload leaves
// it nil even though the built-in space itself exists.
func ensureExternalFiles(sp *space.Space) {
	if sp != nil && sp.IsExternal() && sp.ExternalFiles == nil {
		sp.ExternalFiles = map[string]string{}
	}
}

// canonicalExternalPath returns an absolute, symlink-resolved path when it can
// be resolved, falling back to a cleaned absolute path for missing targets.
func canonicalExternalPath(p string) string {
	if p == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	return filepath.Clean(abs)
}

// sameOrUnderDir reports whether target equals base or lies inside it.
func sameOrUnderDir(base, target string) bool {
	if sameDirPath(base, target) {
		return true
	}
	_, ok := relUnderDir(base, target)
	return ok
}

// slashRel returns target's slash-separated path strictly inside base.
func externalSlashRel(base, target string) (string, bool) {
	rel, ok := relUnderDir(base, target)
	if !ok {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// externalNodePath is the actual disk path of an external-space relative path:
// a standalone file, a document inside an imported folder, or a folder node.
func externalNodePath(sp *space.Space, rel string) string {
	if sp == nil || !sp.IsExternal() {
		return ""
	}
	if full, ok := sp.ExternalFiles[rel]; ok {
		return full
	}
	if alias, sub, ok := sp.ExternalDirOf(rel); ok {
		if dir, ok := sp.ExternalDirs[alias]; ok {
			return filepath.Join(dir, filepath.FromSlash(sub))
		}
	}
	if dir, ok := sp.ExternalDirs[rel]; ok {
		return dir
	}
	return ""
}

// externalScanFilter keeps documents of regular spaces and other imported
// folders out of an imported folder's manifest.
type externalScanFilter struct {
	spaces []string
	others []string
}

func (a *App) externalScanFilter(sp *space.Space, alias string) externalScanFilter {
	var f externalScanFilter
	if a.state != nil {
		for _, s := range a.state.Spaces {
			if s == nil || s.IsExternal() || strings.TrimSpace(s.Root) == "" {
				continue
			}
			f.spaces = append(f.spaces, canonicalExternalPath(s.Root))
		}
	}
	for name, root := range sp.ExternalDirs {
		if name == alias || strings.TrimSpace(root) == "" {
			continue
		}
		f.others = append(f.others, canonicalExternalPath(root))
	}
	return f
}

func (f externalScanFilter) skipDir(canon string) bool {
	for _, root := range f.spaces {
		if sameDirPath(root, canon) {
			return true
		}
	}
	for _, root := range f.others {
		if sameDirPath(root, canon) {
			return true
		}
	}
	return false
}

func (f externalScanFilter) skipFile(canon string) bool {
	for _, root := range f.spaces {
		if sameOrUnderDir(root, canon) {
			return true
		}
	}
	for _, root := range f.others {
		if sameOrUnderDir(root, canon) {
			return true
		}
	}
	return false
}

// scanExternalDir lists the documents under an imported folder as external
// space entries keyed "<alias>/<relative path>". It follows vault.Tree's
// hidden-folder, assets-folder and symlink rules.
func (a *App) scanExternalDir(sp *space.Space, alias, dir string) (map[string]string, error) {
	nodes, err := vault.Tree(dir)
	if err != nil {
		return nil, err
	}
	filter := a.externalScanFilter(sp, alias)
	out := map[string]string{}
	var walk func([]*vault.Node)
	walk = func(nodes []*vault.Node) {
		for _, n := range nodes {
			full := filepath.Join(dir, filepath.FromSlash(n.Path))
			canon := canonicalExternalPath(full)
			if n.Dir {
				if filter.skipDir(canon) {
					continue
				}
				walk(n.Children)
				continue
			}
			if filter.skipFile(canon) {
				continue
			}
			out[alias+"/"+n.Path] = canon
		}
	}
	walk(nodes)
	return out, nil
}

// syncExternalDir reconciles the manifest under one imported folder with the
// files on disk. Entries of documents still held open are kept when their
// files vanished so the missing-file prompts can still resolve them.
func (a *App) syncExternalDir(sp *space.Space, alias string) bool {
	if sp == nil || !sp.IsExternal() {
		return false
	}
	dir, ok := sp.ExternalDirs[alias]
	if !ok {
		return false
	}
	ensureExternalFiles(sp)
	scanned, err := a.scanExternalDir(sp, alias, dir)
	if err != nil {
		// A missing or unreadable root keeps its registered entries so they
		// show as missing instead of silently disappearing.
		return false
	}
	prefix := alias + "/"
	changed := false
	for rel, full := range sp.ExternalFiles {
		if !strings.HasPrefix(rel, prefix) {
			continue
		}
		if _, ok := scanned[rel]; ok {
			continue
		}
		if a.residentDocument(sp.ID, rel) != nil {
			scanned[rel] = full
			continue
		}
		delete(sp.ExternalFiles, rel)
		a.state.Forget(sp.ID, rel)
		a.forgetPicks(sp.ID, rel)
		a.forgetCopied(sp.ID, rel)
		a.forgetReadingPositions(sp.ID, rel)
		_ = history.Forget(a.historyRoot(sp), rel)
		changed = true
	}
	for rel, full := range scanned {
		if sp.ExternalFiles[rel] != full {
			sp.ExternalFiles[rel] = full
			changed = true
		}
	}
	return changed
}

// syncExternalDirs reconciles every imported folder of the external space.
func (a *App) syncExternalDirs(sp *space.Space) bool {
	if sp == nil || !sp.IsExternal() || len(sp.ExternalDirs) == 0 {
		return false
	}
	changed := false
	for alias := range sp.ExternalDirs {
		if a.syncExternalDir(sp, alias) {
			changed = true
		}
	}
	return changed
}

// followExternalRel moves a document's references from one external-space
// path to another without touching the file on disk, as when a standalone
// file's folder is imported or a file moves inside an imported folder.
func (a *App) followExternalRel(sp *space.Space, from, to string) {
	if sp == nil || from == to {
		return
	}
	_ = history.Move(a.historyRoot(sp), from, to)
	a.state.Renamed(sp.ID, from, to)
	a.invalidateResolvedImages()
	a.invalidateConflictsCache()
	if a.dragGrab.active && a.dragGrab.space == sp.ID && a.dragGrab.rel == from {
		a.dragGrab.rel = to
	}
	a.followPicks(sp.ID, from, to)
	a.followCopied(sp.ID, from, sp.ID, to)
	a.followOpen(sp.ID, from, sp.ID, to)
	a.followSplitPaths(sp.ID, from, sp.ID, to)
	a.followDatabaseRecordMove(sp, from, to)
}

// expandExternalRel opens the imported folder and every folder leading to
// rel in the sidebar, reporting whether any folder state changed.
func (a *App) expandExternalRel(sp *space.Space, rel string) bool {
	if sp == nil || !sp.IsExternal() || rel == "" {
		return false
	}
	parts := strings.Split(rel, "/")
	changed := false
	for i := 1; i < len(parts); i++ {
		folder := strings.Join(parts[:i], "/")
		if !sp.IsExpanded(folder) {
			sp.SetExpanded(folder, true)
			changed = true
		}
	}
	return changed
}

// importExternalDir imports dir into the external space, reusing an imported
// folder that already contains it. A new folder absorbs standalone files
// inside it and merges any imported folders nested under it, moving their
// documents and references to the new folder's paths. openFull, when given,
// is resolved to its new external-space path.
func (a *App) importExternalDir(sp *space.Space, dir, openFull string) (alias, rel string, err error) {
	if sp == nil || !sp.IsExternal() {
		return "", "", errors.New(i18n.T("只能导入到外部空间。"))
	}
	ensureExternalFiles(sp)
	clean := canonicalExternalPath(dir)
	info, statErr := os.Stat(clean)
	if statErr != nil {
		return "", "", statErr
	}
	if !info.IsDir() {
		return "", "", errors.New(i18n.T("所选路径不是文件夹。"))
	}
	if filepath.Dir(clean) == clean {
		return "", "", errors.New(i18n.T("无法导入磁盘根目录。"))
	}
	if owner := a.spaceRootAtOrAbove(clean); owner != nil {
		return "", "", fmt.Errorf(i18n.T("该文件夹属于空间「%s」，请在对应空间中打开。"), owner.Name)
	}
	if openFull != "" {
		openFull = canonicalExternalPath(openFull)
	}
	// Reuse an imported folder that already contains dir. Pick the deepest
	// one, so legacy nested imports still answer with the folder holding the
	// document.
	var rootName, rootPath string
	for name, root := range sp.ExternalDirs {
		rp := canonicalExternalPath(root)
		if !sameOrUnderDir(rp, clean) {
			continue
		}
		if openFull != "" && !sameOrUnderDir(rp, openFull) {
			continue
		}
		if len(rp) > len(rootPath) {
			rootName, rootPath = name, rp
		}
	}
	if rootName != "" {
		if a.syncExternalDir(sp, rootName) {
			a.saveState()
			a.refreshExternalTree(sp)
			a.refreshSearch()
		}
		if openFull != "" {
			if r, ok := externalSlashRel(rootPath, openFull); ok {
				if _, exists := sp.ExternalFiles[rootName+"/"+r]; exists {
					rel = rootName + "/" + r
				}
			}
		}
		if rel != "" {
			if a.expandExternalRel(sp, rel) {
				a.saveState()
			}
		} else if !sp.IsExpanded(rootName) {
			sp.SetExpanded(rootName, true)
			a.saveState()
		}
		return rootName, rel, nil
	}
	alias = sp.AddExternalDir(clean)
	if alias == "" {
		return "", "", errors.New(i18n.T("无法导入此文件夹。"))
	}
	// Imported folders under clean become part of the new folder's tree.
	type mergedRoot struct{ name, root, relDir string }
	var merged []mergedRoot
	for name, root := range sp.ExternalDirs {
		if name == alias {
			continue
		}
		if relDir, ok := externalSlashRel(clean, canonicalExternalPath(root)); ok {
			merged = append(merged, mergedRoot{name: name, root: root, relDir: relDir})
			delete(sp.ExternalDirs, name)
		}
	}
	scanned, scanErr := a.scanExternalDir(sp, alias, clean)
	if scanErr != nil {
		delete(sp.ExternalDirs, alias)
		for _, m := range merged {
			sp.ExternalDirs[m.name] = m.root
		}
		return "", "", scanErr
	}
	type absorbedEntry struct{ from, to, full string }
	var absorbed []absorbedEntry
	for oldRel, full := range sp.ExternalFiles {
		canonFull := canonicalExternalPath(full)
		r, ok := externalSlashRel(clean, canonFull)
		if !ok {
			continue
		}
		to := alias + "/" + r
		if to == oldRel {
			continue
		}
		absorbed = append(absorbed, absorbedEntry{from: oldRel, to: to, full: full})
		if _, exists := scanned[to]; !exists {
			scanned[to] = full
		}
	}
	for key, full := range scanned {
		sp.ExternalFiles[key] = full
	}
	for _, mv := range absorbed {
		delete(sp.ExternalFiles, mv.from)
	}
	// Folder-level references of merged roots (expanded folders, pinned
	// folders, order and sort keys) follow their new prefix.
	for _, m := range merged {
		a.state.Renamed(sp.ID, m.name, alias+"/"+m.relDir)
	}
	for _, mv := range absorbed {
		a.followExternalRel(sp, mv.from, mv.to)
	}
	sp.SetExpanded(alias, true)
	if openFull != "" {
		if r, ok := externalSlashRel(clean, openFull); ok {
			if fullRel := alias + "/" + r; sp.ExternalFiles[fullRel] != "" {
				rel = fullRel
				a.expandExternalRel(sp, rel)
			}
		}
	}
	a.saveState()
	a.refreshExternalTree(sp)
	a.refreshSearch()
	return alias, rel, nil
}

// spaceRootAtOrAbove returns a regular space whose root contains dir or is dir.
func (a *App) spaceRootAtOrAbove(dir string) *space.Space {
	if a.state == nil {
		return nil
	}
	for _, sp := range a.state.Spaces {
		if sp == nil || sp.IsExternal() || strings.TrimSpace(sp.Root) == "" {
			continue
		}
		root := canonicalExternalPath(sp.Root)
		if sameOrUnderDir(root, dir) {
			return sp
		}
	}
	return nil
}

// externalRelForFull returns the external-space path of full if an imported
// folder already covers it.
func (a *App) externalRelForFull(sp *space.Space, full string) string {
	full = canonicalExternalPath(full)
	for alias, root := range sp.ExternalDirs {
		if r, ok := externalSlashRel(canonicalExternalPath(root), full); ok {
			rel := alias + "/" + r
			if sp.ExternalFiles[rel] == full {
				return rel
			}
		}
	}
	return ""
}

// registerExternalFile records full in the external space and returns its
// path there. When auto-import is on, its parent folder is imported first so
// the collection lists every document beside it; files already inside an
// imported folder reuse its prefix.
func (a *App) registerExternalFile(sp *space.Space, full string) string {
	if sp == nil || !sp.IsExternal() || !filepath.IsAbs(full) {
		return ""
	}
	ensureExternalFiles(sp)
	full = canonicalExternalPath(full)
	if rel := a.externalRelForFull(sp, full); rel != "" {
		return rel
	}
	if a.prefs != nil && a.prefs.ExternalAutoImport {
		alias, rel, err := a.importExternalDir(sp, filepath.Dir(full), full)
		if err == nil && rel != "" {
			_ = alias
			return rel
		}
		// Importing may fail for a filesystem root or an overlapping folder;
		// fall back to registering the single file.
	}
	if alias, root, ok := func() (string, string, bool) {
		for alias, root := range sp.ExternalDirs {
			if sameOrUnderDir(canonicalExternalPath(root), full) {
				if r, ok := externalSlashRel(canonicalExternalPath(root), full); ok {
					return alias, r, true
				}
			}
		}
		return "", "", false
	}(); ok {
		key := alias + "/" + root
		sp.ExternalFiles[key] = full
		return key
	}
	return sp.AddExternal(full)
}

// forgetExternalDir removes an imported folder and its document references,
// leaving the files on disk untouched.
func (a *App) forgetExternalDir(sp *space.Space, alias string) {
	if sp == nil || !sp.IsExternal() {
		return
	}
	if _, ok := sp.ExternalDirs[alias]; !ok {
		return
	}
	if !a.flush() {
		return
	}
	prefix := alias + "/"
	var rels []string
	for rel := range sp.ExternalFiles {
		if strings.HasPrefix(rel, prefix) {
			rels = append(rels, rel)
		}
	}
	for _, rel := range rels {
		if d := a.residentDocument(sp.ID, rel); d != nil {
			rel = d.rel
		}
		for _, d := range a.residentDocuments() {
			if d.space == sp && d.rel == rel {
				a.replaceReferences(d, nil)
			}
		}
		a.forgetPicks(sp.ID, rel)
		a.forgetCopied(sp.ID, rel)
		a.state.Forget(sp.ID, rel)
		a.forgetReadingPositions(sp.ID, rel)
		delete(sp.ExternalFiles, rel)
		_ = history.Forget(a.historyRoot(sp), rel)
	}
	a.state.Forget(sp.ID, alias)
	delete(sp.ExternalDirs, alias)
	a.saveState()
	a.refreshExternalTree(sp)
	a.refreshSearch()
	a.notify("已移除导入的文件夹「%s」，文件保留在原位置。", alias)
}

// importExternalDirForDoc runs the folder-import action for an external
// document's context menu.
func (a *App) importExternalDirForDoc(sp *space.Space, rel string) {
	full, err := resolveFile(sp, rel)
	if err != nil {
		a.notify("无法导入文件夹。%v", err)
		return
	}
	alias, _, err := a.importExternalDir(sp, filepath.Dir(full), full)
	if err != nil {
		a.notify("无法导入文件夹。%v", err)
		return
	}
	a.notify("已导入文件夹「%s」。", alias)
}
