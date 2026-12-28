package app

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Ciao1019/ArcMD/internal/fsutil"
	"github.com/Ciao1019/ArcMD/internal/space"
	"github.com/Ciao1019/ArcMD/internal/spacegit"
	"github.com/Ciao1019/ArcMD/internal/vault"
)

// gitGlobalKey is the single credential and state key for the global Spaces
// Git repository.
const gitGlobalKey = "global"

// canonicalPathAny resolves symlinks on p or its nearest existing ancestor so
// paths under macOS /var -> /private/var compare consistently even before a
// child directory is created on disk.
func canonicalPathAny(p string) string {
	if strings.TrimSpace(p) == "" {
		return ""
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	cur := filepath.Clean(p)
	var tail []string
	for {
		if eval, err := filepath.EvalSymlinks(cur); err == nil {
			for i := len(tail) - 1; i >= 0; i-- {
				eval = filepath.Join(eval, tail[i])
			}
			return eval
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return filepath.Clean(p)
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
}

// gitRoot returns the single global Git working tree directory that holds all
// managed Spaces (default ~/.arcmd/spaces, or prefs.SpacesDir when customized).
func (a *App) gitRoot() string {
	if a == nil {
		return ""
	}
	dir := strings.TrimSpace(a.defaultSpacesDir())
	if dir == "" {
		return ""
	}
	return filepath.Clean(dir)
}

// gitSpacePrefix returns sp's slash-separated folder path relative to
// a.gitRoot() when sp is a non-external Space located inside gitRoot.
func (a *App) gitSpacePrefix(sp *space.Space) (string, bool) {
	if a == nil || sp == nil || sp.IsExternal() || sp.TemporarySpace {
		return "", false
	}
	root := a.gitRoot()
	if root == "" || strings.TrimSpace(sp.Root) == "" {
		return "", false
	}
	base := canonicalPathAny(root)
	target := canonicalPathAny(sp.Root)
	if (runtime.GOOS == "darwin" || runtime.GOOS == "windows") && strings.EqualFold(base, target) {
		return "", false
	}
	rel, err := filepath.Rel(base, target)
	if err != nil || rel == "" || rel == "." || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	slash := strings.Trim(filepath.ToSlash(rel), "/")
	if slash == "" || slash == "." {
		return "", false
	}
	return slash, true
}

// gitManagedSpace reports whether sp lives inside the global Git root.
func (a *App) gitManagedSpace(sp *space.Space) bool {
	_, ok := a.gitSpacePrefix(sp)
	return ok
}

// gitSpaces returns all non-external Spaces located inside a.gitRoot().
func (a *App) gitSpaces() []*space.Space {
	if a == nil || a.state == nil {
		return nil
	}
	var out []*space.Space
	for _, sp := range a.state.Spaces {
		if a.gitManagedSpace(sp) {
			out = append(out, sp)
		}
	}
	return out
}

// gitOutsideSpaces returns non-external Spaces whose Root is outside
// a.gitRoot() and does not contain a.gitRoot().
func (a *App) gitOutsideSpaces() []*space.Space {
	if a == nil || a.state == nil {
		return nil
	}
	root := a.gitRoot()
	if root == "" {
		return nil
	}
	var out []*space.Space
	for _, sp := range a.state.Spaces {
		if sp == nil || sp.IsExternal() || sp.TemporarySpace || strings.TrimSpace(sp.Root) == "" {
			continue
		}
		if a.gitManagedSpace(sp) || pathsReferToSameDir(sp.Root, root) || isStrictSubpath(sp.Root, root) {
			continue
		}
		out = append(out, sp)
	}
	return out
}

// gitLegacySpaces returns managed Spaces under a.gitRoot() that still contain
// their own nested .git directory or gitfile from the single-Space Git layout.
func (a *App) gitLegacySpaces() []*space.Space {
	var out []*space.Space
	for _, sp := range a.gitSpaces() {
		if _, err := os.Lstat(filepath.Join(sp.Root, ".git")); err == nil {
			out = append(out, sp)
		}
	}
	return out
}

// gitRepoRel converts a Space-relative document path (sp, docRel) into a
// repository-relative slash path (<spaceFolder>/<docRel>).
func (a *App) gitRepoRel(sp *space.Space, docRel string) (string, bool) {
	prefix, ok := a.gitSpacePrefix(sp)
	if !ok {
		return "", false
	}
	clean := strings.TrimPrefix(path.Clean(filepath.ToSlash(docRel)), "./")
	clean = strings.TrimPrefix(clean, "/")
	if clean == "" || clean == "." {
		return prefix, true
	}
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", false
	}
	return prefix + "/" + clean, true
}

// gitResolveRepoPath resolves a repository-relative slash path back into its
// owning Space and Space-relative document path. Root-level repository files
// such as .gitignore or .arcmd-spaces.json return (nil, cleanRel, false).
func (a *App) gitResolveRepoPath(repoRel string) (*space.Space, string, bool) {
	clean := strings.TrimPrefix(path.Clean(filepath.ToSlash(repoRel)), "./")
	clean = strings.TrimPrefix(clean, "/")
	if clean == "" || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return nil, clean, false
	}
	if a == nil || a.state == nil {
		return nil, clean, false
	}
	var best *space.Space
	var bestPrefix string
	for _, sp := range a.state.Spaces {
		prefix, ok := a.gitSpacePrefix(sp)
		if !ok {
			continue
		}
		if strings.HasPrefix(clean, prefix+"/") && len(prefix) > len(bestPrefix) {
			best, bestPrefix = sp, prefix
		}
	}
	if best == nil && (runtime.GOOS == "darwin" || runtime.GOOS == "windows") {
		lower := strings.ToLower(clean)
		for _, sp := range a.state.Spaces {
			prefix, ok := a.gitSpacePrefix(sp)
			if !ok {
				continue
			}
			if strings.HasPrefix(lower, strings.ToLower(prefix)+"/") && len(prefix) > len(bestPrefix) {
				best, bestPrefix = sp, prefix
			}
		}
	}
	if best == nil {
		return nil, clean, false
	}
	return best, clean[len(bestPrefix)+1:], true
}

// gitNormalizeRepoRel resolves rel as a repository-relative slash path, falling
// back to prefixing the active managed Space when rel names a path inside it.
func (a *App) gitNormalizeRepoRel(rel string) string {
	clean := strings.TrimPrefix(path.Clean(filepath.ToSlash(rel)), "./")
	clean = strings.TrimPrefix(clean, "/")
	if clean == "" || clean == "." {
		return ""
	}
	if _, _, ok := a.gitResolveRepoPath(clean); ok {
		return clean
	}
	root := a.gitRoot()
	if root != "" {
		if _, ok := a.gitPanel.changeAt[clean]; ok {
			return clean
		}
		if pm := a.gitPanel.snap.PendingMerge; pm != nil {
			for _, cf := range pm.Conflicts {
				if cf.Path == clean {
					return clean
				}
			}
		}
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(clean))); err == nil {
			return clean
		}
	}
	if sp := a.state.ActiveSpace(); a.gitManagedSpace(sp) {
		if prefixed, ok := a.gitRepoRel(sp, clean); ok {
			return prefixed
		}
	}
	return clean
}

// gitOpenRepoFile opens a repository-relative file in its owning Space (or with
// the system default app for root-level repository files).
func (a *App) gitOpenRepoFile(repoRel string) {
	repoRel = a.gitNormalizeRepoRel(repoRel)
	if sp, docRel, ok := a.gitResolveRepoPath(repoRel); ok && sp != nil {
		a.openSpaceFile(sp.ID, docRel)
		return
	}
	if root := a.gitRoot(); root != "" {
		if full, err := vault.Resolve(root, repoRel); err == nil {
			a.openWithDefaultApp(full)
		}
	}
}

// gitDisplayRel replaces the leading Space folder in repoRel with the Space's
// human-readable Name for display in file subtitles.
func (a *App) gitDisplayRel(repoRel string) string {
	sp, docRel, ok := a.gitResolveRepoPath(repoRel)
	if !ok || sp == nil || strings.TrimSpace(sp.Name) == "" {
		return repoRel
	}
	return sp.Name + "/" + docRel
}

// gitFileFolder formats the subtitle line (Space / subfolder · time) for a
// repository-relative file in the Git panel.
func (a *App) gitFileFolder(repoRel, when string) string {
	return gitFolder(a.gitDisplayRel(repoRel), when)
}

func spaceToManifestEntry(sp *space.Space) spacegit.SpaceManifestEntry {
	e := spacegit.SpaceManifestEntry{
		ID:              sp.ID,
		Name:            sp.Name,
		Icon:            sp.Icon,
		Symbol:          sp.Symbol,
		Color:           sp.Color,
		PinsCollapsed:   sp.PinsCollapsed,
		AttachmentsDir:  sp.AttachmentsDir,
		PerDocAssets:    sp.PerDocAssets,
		DocSubdirAssets: sp.DocSubdirAssets,
		AssetsDirName:   sp.AssetsDirName,
	}
	if len(sp.Pins) > 0 {
		e.Pins = slices.Clone(sp.Pins)
	}
	if len(sp.Order) > 0 {
		e.Order = make(map[string][]string, len(sp.Order))
		for k, v := range sp.Order {
			if len(v) > 0 {
				e.Order[k] = slices.Clone(v)
			}
		}
	}
	if len(sp.Sort) > 0 {
		e.Sort = maps.Clone(sp.Sort)
	}
	if sp.Theme != nil {
		e.Theme = &spacegit.SpaceThemeEntry{
			Colors:       slices.Clone(sp.Theme.Colors),
			Appearance:   sp.Theme.Appearance,
			Intensity:    sp.Theme.Intensity,
			Noise:        sp.Theme.Noise,
			TimeGradient: sp.Theme.TimeGradient,
		}
	}
	return e
}

func applyManifestEntryToSpace(sp *space.Space, e spacegit.SpaceManifestEntry) bool {
	before := spaceToManifestEntry(sp)
	if e.Name != "" {
		sp.Name = e.Name
	}
	sp.Icon = e.Icon
	sp.Symbol = e.Symbol
	if e.Color != "" {
		sp.Color = e.Color
	}
	if e.Theme != nil {
		sp.Theme = &space.Theme{
			Colors:       slices.Clone(e.Theme.Colors),
			Appearance:   e.Theme.Appearance,
			Intensity:    e.Theme.Intensity,
			Noise:        e.Theme.Noise,
			TimeGradient: e.Theme.TimeGradient,
		}
	} else {
		sp.Theme = nil
	}
	if len(e.Pins) > 0 {
		sp.Pins = slices.Clone(e.Pins)
	} else {
		sp.Pins = nil
	}
	sp.PinsCollapsed = e.PinsCollapsed
	if len(e.Order) > 0 {
		sp.Order = make(map[string][]string, len(e.Order))
		for k, v := range e.Order {
			sp.Order[k] = slices.Clone(v)
		}
	} else {
		sp.Order = nil
	}
	if len(e.Sort) > 0 {
		sp.Sort = maps.Clone(e.Sort)
	} else {
		sp.Sort = nil
	}
	sp.AttachmentsDir = e.AttachmentsDir
	sp.PerDocAssets = e.PerDocAssets
	sp.DocSubdirAssets = e.DocSubdirAssets
	sp.AssetsDirName = e.AssetsDirName
	after := spaceToManifestEntry(sp)
	b1, _ := spacegit.EncodeSpacesManifest(spacegit.SpacesManifest{Spaces: map[string]spacegit.SpaceManifestEntry{"_": before}})
	b2, _ := spacegit.EncodeSpacesManifest(spacegit.SpacesManifest{Spaces: map[string]spacegit.SpaceManifestEntry{"_": after}})
	return string(b1) != string(b2)
}

func (a *App) buildGitSpacesManifest() spacegit.SpacesManifest {
	m := spacegit.SpacesManifest{
		Version: spacegit.SpacesManifestVersion,
		Spaces:  map[string]spacegit.SpaceManifestEntry{},
	}
	for _, sp := range a.gitSpaces() {
		if prefix, ok := a.gitSpacePrefix(sp); ok {
			m.Spaces[prefix] = spaceToManifestEntry(sp)
		}
	}
	return m
}

// writeGitSpacesManifest writes gitRoot/.arcmd-spaces.json unconditionally.
func (a *App) writeGitSpacesManifest() (bool, error) {
	root := a.gitRoot()
	if root == "" {
		return false, errors.New("empty git root")
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return false, err
	}
	return spacegit.WriteSpacesManifest(root, a.buildGitSpacesManifest())
}

// syncGitSpacesManifestOnSave refreshes .arcmd-spaces.json when it is already
// tracked on disk and no Git operation or pending merge is in progress.
func (a *App) syncGitSpacesManifestOnSave() {
	if a == nil || a.gitApplyingManifest {
		return
	}
	root := a.gitRoot()
	if root == "" {
		return
	}
	p := &a.gitPanel
	if p.busy != gitIdle && p.busy != gitReading {
		return
	}
	manifestPath := filepath.Join(root, spacegit.SpacesManifestFile)
	if _, err := os.Stat(manifestPath); err != nil {
		return
	}
	if !spacegit.IsRepo(root) || p.snap.PendingMerge != nil || !spacegit.MergeSince(root).IsZero() {
		return
	}
	if changed, err := a.writeGitSpacesManifest(); err == nil && changed {
		a.onGitSpaceChanged("")
	}
}

// applyGitSpacesManifest imports Space metadata and newly pulled Space folders
// from gitRoot/.arcmd-spaces.json into a.state and spaces.json.
func (a *App) applyGitSpacesManifest() bool {
	root := a.gitRoot()
	if a == nil || a.state == nil || root == "" {
		return false
	}
	m, ok, err := spacegit.ReadSpacesManifest(root)
	if err != nil || !ok || len(m.Spaces) == 0 {
		return false
	}
	a.gitApplyingManifest = true
	defer func() { a.gitApplyingManifest = false }()

	changed := false
	for _, folder := range slices.Sorted(maps.Keys(m.Spaces)) {
		clean := strings.Trim(path.Clean(filepath.ToSlash(folder)), "/")
		if clean == "" || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, ".") {
			continue
		}
		dir := filepath.Join(root, filepath.FromSlash(clean))
		st, statErr := os.Stat(dir)
		if statErr != nil || !st.IsDir() {
			continue
		}
		entry := m.Spaces[folder]
		sp := a.findSpaceByRoot(dir)
		if sp == nil {
			name := cmp.Or(strings.TrimSpace(entry.Name), path.Base(clean))
			sp = a.state.Add(name, dir)
			if entry.ID != "" && a.state.Get(entry.ID) == nil {
				oldID := sp.ID
				sp.ID = entry.ID
				if a.state.Active == oldID {
					a.state.Active = entry.ID
				}
			}
			applyManifestEntryToSpace(sp, entry)
			changed = true
			continue
		}
		if applyManifestEntryToSpace(sp, entry) {
			changed = true
		}
	}
	if !changed {
		return false
	}
	if a.store != nil {
		_ = a.store.Save(a.state)
	}
	a.syncWatches()
	a.sidebarChanged()
	return true
}

// migrateLegacyGitRemoteIfUnset copies remote URL, credentials, and author from
// a legacy single-Space repository when global Git has no remote configured yet.
func (a *App) migrateLegacyGitRemoteIfUnset() (migratedCfg *spacegit.RemoteConfig, author [2]string) {
	if a == nil || a.state == nil {
		return nil, [2]string{}
	}
	globalCfg := a.loadGitRemoteConfig()
	hasGlobal := strings.TrimSpace(globalCfg.URL) != "" || globalCfg.AuthType != spacegit.AuthNone
	if p := &a.gitPanel; strings.TrimSpace(p.planned) != "" {
		hasGlobal = true
	}
	if hasGlobal {
		return nil, [2]string{}
	}

	type candidate struct {
		sp     *space.Space
		cfg    spacegit.RemoteConfig
		author [2]string
	}
	var found []candidate
	for _, sp := range a.state.Spaces {
		if sp == nil || sp.IsExternal() || sp.TemporarySpace {
			continue
		}
		cfg := a.loadLegacySpaceGitRemoteConfig(sp)
		var own [2]string
		if spacegit.IsRepo(sp.Root) {
			own[0], own[1] = spacegit.OwnAuthor(sp.Root)
		}
		if strings.TrimSpace(cfg.URL) != "" || cfg.AuthType != spacegit.AuthNone || own[0] != "" || own[1] != "" {
			found = append(found, candidate{sp: sp, cfg: cfg, author: own})
		}
	}
	if len(found) == 0 {
		return nil, [2]string{}
	}
	// Adopt author from the first legacy space that set one.
	for _, c := range found {
		if c.author[0] != "" || c.author[1] != "" {
			author = c.author
			break
		}
	}
	// Adopt remote credentials if exactly one distinct non-empty remote URL was configured.
	var picked *candidate
	for i := range found {
		u := strings.TrimSpace(found[i].cfg.URL)
		if u == "" {
			continue
		}
		if picked == nil {
			picked = &found[i]
		} else if strings.TrimSpace(picked.cfg.URL) != u {
			return nil, author
		}
	}
	if picked == nil {
		return nil, author
	}
	for _, kv := range [][2]string{
		{"remote-url", strings.TrimSpace(picked.cfg.URL)},
		{"auth", gitAuthSecretString(picked.cfg.AuthType)},
		{"user", picked.cfg.Username},
		{"token", picked.cfg.Token},
		{"ssh-path", picked.cfg.SSHKeyPath},
		{"ssh-pass", picked.cfg.SSHPassphrase},
	} {
		_ = putGitSecret(a.gitSecrets(), gitSecretKey(gitGlobalKey, kv[0]), kv[1])
	}
	cfg := picked.cfg
	return &cfg, author
}

// archiveLegacySpaceGit moves any nested <Space>/.git under a.gitRoot() into
// <ConfigDir>/git-backups/<folder>-<timestamp>.git so standard Git tracks all
// documents inside those Space folders while preserving old history safely.
func (a *App) archiveLegacySpaceGit() ([]string, error) {
	legacy := a.gitLegacySpaces()
	if len(legacy) == 0 {
		return nil, nil
	}
	cfg, author := a.migrateLegacyGitRemoteIfUnset()
	root := a.gitRoot()
	backupBase := filepath.Join(a.cfg.ConfigDir, "git-backups")
	if err := os.MkdirAll(backupBase, 0o700); err != nil {
		return nil, err
	}
	stamp := a.gitNow().Format("20060102-150405")
	var archived []string
	for _, sp := range legacy {
		src := filepath.Join(sp.Root, ".git")
		if _, err := os.Lstat(src); err != nil {
			continue
		}
		prefix, _ := a.gitSpacePrefix(sp)
		safeName := strings.NewReplacer("/", "_", `\`, "_", ":", "_").Replace(cmp.Or(prefix, sp.ID))
		dst := uniquePath(backupBase, fmt.Sprintf("%s-%s.git", safeName, stamp))
		if err := movePathAcrossVolumes(src, dst); err != nil {
			return archived, err
		}
		archived = append(archived, dst)
	}
	if root != "" && spacegit.IsRepo(root) {
		if cfg != nil && strings.TrimSpace(cfg.URL) != "" {
			if _, curURL, err := spacegit.GetRemote(root); err == nil && strings.TrimSpace(curURL) == "" {
				_ = spacegit.SetRemote(root, cmp.Or(cfg.Name, "origin"), cfg.URL)
			}
		}
		if author[0] != "" || author[1] != "" {
			if curName, curMail := spacegit.OwnAuthor(root); curName == "" && curMail == "" {
				_ = spacegit.SetAuthor(root, author[0], author[1])
			}
		}
	} else {
		if cfg != nil && strings.TrimSpace(cfg.URL) != "" {
			a.gitPanel.planned = strings.TrimSpace(cfg.URL)
		}
		if author[0] != "" || author[1] != "" {
			a.gitPanel.plannedAuthor = author
		}
	}
	return archived, nil
}

func uniquePath(dir, name string) string {
	cand := filepath.Join(dir, name)
	if _, err := os.Lstat(cand); errors.Is(err, os.ErrNotExist) {
		return cand
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 2; ; i++ {
		cand = filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, i, ext))
		if _, err := os.Lstat(cand); errors.Is(err, os.ErrNotExist) {
			return cand
		}
	}
}

func movePathAcrossVolumes(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		data, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		if err := fsutil.WriteFileAtomic(dst, data, info.Mode().Perm()); err != nil {
			return err
		}
		return os.Remove(src)
	}
	if err := copyDirRecursive(src, dst); err != nil {
		_ = os.RemoveAll(dst)
		return err
	}
	return os.RemoveAll(src)
}

func copyDirRecursive(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			link, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		}
		if d.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm()|0o700)
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(out, in)
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
}

// gitArchiveLegacyAction archives nested <Space>/.git folders when global Git
// is already active and refreshes the panel.
func (a *App) gitArchiveLegacyAction() {
	p := &a.gitPanel
	if p.busy != gitIdle && p.busy != gitReading {
		return
	}
	archived, err := a.archiveLegacySpaceGit()
	if err != nil {
		a.notify("归档旧版 Git 记录失败。%v", gitWhy(err))
		return
	}
	if len(archived) > 0 {
		if spacegit.IsRepo(a.gitRoot()) {
			_, _ = a.writeGitSpacesManifest()
		}
		a.notify("已将旧版单空间 .git 备份到配置目录，并纳入全局版本控制。")
		a.refreshGitPanel()
	}
}

// moveOutsideSpacesIntoGitRoot moves all non-external Spaces located outside
// a.gitRoot() into subfolders of a.gitRoot() so global Git tracks them.
func (a *App) moveOutsideSpacesIntoGitRoot() {
	p := &a.gitPanel
	if p.busy != gitIdle && p.busy != gitReading {
		return
	}
	outside := a.gitOutsideSpaces()
	if len(outside) == 0 {
		return
	}
	root := a.gitRoot()
	if root == "" {
		return
	}
	if !a.flush() {
		return
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		a.notify("迁入主空间目录失败。%v", err)
		return
	}
	moved := 0
	for _, sp := range outside {
		baseName := strings.TrimSpace(filepath.Base(sp.Root))
		if baseName == "" || baseName == "." || baseName == string(filepath.Separator) || strings.HasPrefix(baseName, ".") {
			baseName = filepath.Base(a.defaultRoot(sp.Name))
		}
		target := uniquePath(root, baseName)
		a.releasePDFHandles(sp, "")
		a.beforeFolderChange(sp)
		if st, err := os.Stat(sp.Root); err == nil && st.IsDir() {
			if err := movePathAcrossVolumes(sp.Root, target); err != nil {
				a.notify("迁入空间「%s」失败。%v", sp.Name, err)
				continue
			}
		} else if err := os.MkdirAll(target, 0o755); err != nil {
			a.notify("迁入空间「%s」失败。%v", sp.Name, err)
			continue
		}
		sp.Root = target
		hr := a.historyRoot(sp)
		for _, d := range a.residentDocuments() {
			if d.space == sp {
				d.historyRoot = hr
			}
		}
		delete(a.pageTrees, sp.ID)
		a.invalidatePageDBCache(sp.ID)
		moved++
	}
	if moved == 0 {
		return
	}
	if len(a.gitLegacySpaces()) > 0 {
		_, _ = a.archiveLegacySpaceGit()
	}
	a.invalidateConflictsCache()
	a.invalidateResolvedImages()
	a.home.indexDirty = true
	a.saveState()
	if spacegit.IsRepo(root) {
		_, _ = a.writeGitSpacesManifest()
	}
	a.syncWatches()
	a.refreshTree()
	a.refreshSearch()
	if a.settingsOpen && a.settingsTab == tabSpaces {
		a.refreshSettingsSpacesCache()
	}
	a.refreshGitPanel()
	a.notify("已迁入主空间目录。")
}

// flushGitSpaces saves all dirty open documents across Spaces inside gitRoot.
func (a *App) flushGitSpaces() bool {
	for _, d := range a.residentDocuments() {
		if a.gitManagedSpace(d.space) && d.hasUnsavedChanges() {
			ok := false
			a.withDocument(d, func() { ok = a.flushCurrent() })
			if !ok {
				a.showSaveFailure(d)
				return false
			}
		}
	}
	return true
}

// gitLockedRepoPaths collects read-only locked paths across all managed Spaces
// as repository-relative slash paths (<spaceFolder>/<docRel>).
func (a *App) gitLockedRepoPaths() map[string]bool {
	var out map[string]bool
	for _, sp := range a.gitSpaces() {
		for rel, on := range sp.ReadOnlyDocs {
			if !on {
				continue
			}
			repoRel, ok := a.gitRepoRel(sp, rel)
			if !ok {
				continue
			}
			if out == nil {
				out = map[string]bool{}
			}
			out[repoRel] = true
		}
	}
	return out
}

// reloadOpenDocsForGitSpaces reloads open documents and follows case renames
// across every managed Space under gitRoot.
func (a *App) reloadOpenDocsForGitSpaces() {
	for _, sp := range a.gitSpaces() {
		a.followNames(sp)
		a.reloadOpenDocsForSpace(sp)
	}
}

// gitKeepsGlobal records pre-overwrite backups into a.bin (最近删除) across all
// managed Spaces, resolving repository-relative paths to their owning Space.
func (a *App) gitKeepsGlobal() (kept map[string]bool, keep func(repoRel string) error) {
	bin := a.bin
	type spaceSnap struct {
		id, name, root string
		prefix         string
	}
	var snaps []spaceSnap
	for _, sp := range a.gitSpaces() {
		if prefix, ok := a.gitSpacePrefix(sp); ok {
			snaps = append(snaps, spaceSnap{id: sp.ID, name: sp.Name, root: sp.Root, prefix: prefix})
		}
	}
	now := time.Now()
	kept = map[string]bool{}
	return kept, func(repoRel string) error {
		clean := strings.TrimPrefix(path.Clean(filepath.ToSlash(repoRel)), "./")
		clean = strings.TrimPrefix(clean, "/")
		var best *spaceSnap
		for i := range snaps {
			if strings.HasPrefix(clean, snaps[i].prefix+"/") && (best == nil || len(snaps[i].prefix) > len(best.prefix)) {
				best = &snaps[i]
			}
		}
		if best == nil {
			// Root-level file outside any Space (e.g. .gitignore / .arcmd-spaces.json):
			// allow Git checkout/discard without failing trashbin vault resolution.
			return nil
		}
		docRel := clean[len(best.prefix)+1:]
		entry, err := bin.AddFile(best.id, best.name, best.root, docRel, now)
		if err == nil && entry.ID != "" {
			kept[clean] = true
		}
		return err
	}
}
