package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/uitest"
	"github.com/Ciao1019/ArcMD/internal/vault"
	"github.com/egoist/mygo"
)

func externalDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func externalDoc(t *testing.T, root, rel, text string) string {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return full
}

func TestExternalImportCurrentFolderFromMenu(t *testing.T) {
	a, tt := newTestApp(t)
	dir := externalDir(t)
	homeFile := externalDoc(t, dir, "首页.md", "# 首页\n\n根内容\n")
	siblingFile := externalDoc(t, dir, "Sibling.md", "# 兄弟\n\n兄弟内容\n")
	externalDoc(t, dir, "Sub/子文档.md", "# 子文档\n\n子内容\n")
	deepFile := externalDoc(t, dir, "Sub/Deep/深层.md", "# 深层\n\n深层内容\n")
	externalDoc(t, dir, "note.txt", "plain text")
	externalDoc(t, dir, ".hidden/秘密.md", "# 秘密")
	externalDoc(t, dir, "assets/pic.md", "# Pic")
	if !a.openSystemFile(siblingFile) || !a.openSystemFile(homeFile) {
		t.Fatal("open")
	}
	sp := a.doc.space
	if !sp.IsExternal() || len(sp.ExternalDirs) != 0 {
		t.Fatalf("unexpected initial state: %+v", sp)
	}
	a.toggleFavorite(sp, "Sibling.md")
	a.togglePin(sp, a.doc.rel)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	a.doc.ed.ReplaceText(nil, "未保存 ")
	tt.Frame()
	if err := tt.RightClick("首页"); err != nil {
		t.Fatal(err)
	}
	if err := uitest.ChooseMenuItem(tt, "导入当前文件夹目录"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	alias := ""
	for name, root := range sp.ExternalDirs {
		if root == dir {
			alias = name
		}
	}
	if alias == "" || len(sp.ExternalDirs) != 1 {
		t.Fatalf("imported dirs = %+v", sp.ExternalDirs)
	}
	if len(sp.ExternalFiles) != 4 {
		t.Fatalf("external files = %+v", sp.ExternalFiles)
	}
	for key, want := range map[string]string{
		alias + "/首页.md":          homeFile,
		alias + "/Sibling.md":     siblingFile,
		alias + "/Sub/子文档.md":     filepath.Join(dir, "Sub", "子文档.md"),
		alias + "/Sub/Deep/深层.md": deepFile,
	} {
		if got := sp.ExternalFiles[key]; got != want {
			t.Fatalf("ExternalFiles[%q] = %q, want %q (all %+v)", key, got, want, sp.ExternalFiles)
		}
	}
	if _, ok := sp.ExternalFiles["首页.md"]; ok {
		t.Fatal("standalone entry survived import")
	}
	if a.doc.rel != alias+"/首页.md" || a.doc.fullPath() != homeFile || !a.doc.dirty() {
		t.Fatalf("open doc after import: rel=%q full=%q dirty=%v", a.doc.rel, a.doc.fullPath(), a.doc.dirty())
	}
	if !sp.IsExpanded(alias) {
		t.Fatal("imported folder did not open")
	}
	if !a.state.IsFavorite(sp.ID, alias+"/Sibling.md") || a.state.IsFavorite(sp.ID, "Sibling.md") {
		t.Fatal("favorite did not follow import")
	}
	if !sp.IsPinned(alias+"/首页.md") || sp.IsPinned("首页.md") {
		t.Fatal("pin did not follow import")
	}
	if node := vault.Find(a.tree, alias); node == nil || !node.Dir || len(node.Children) != 3 {
		t.Fatalf("folder tree = %+v", a.tree)
	}
	if node := vault.Find(a.tree, alias+"/Sub/Deep/深层.md"); node == nil || node.Dir {
		t.Fatalf("nested doc missing: %+v", a.tree)
	}
	if vault.Find(a.tree, alias+"/.hidden/秘密.md") != nil || vault.Find(a.tree, alias+"/assets/pic.md") != nil || vault.Find(a.tree, alias+"/note.txt") != nil {
		t.Fatalf("tree included excluded entries: %+v", a.tree)
	}
	if !tt.HasText(alias) {
		t.Fatalf("sidebar did not show imported folder: %v", tt.Texts())
	}
	if !a.flush() {
		t.Fatal("save")
	}
	if data, err := os.ReadFile(homeFile); err != nil || !strings.Contains(string(data), "未保存") {
		t.Fatalf("saved %s: %v", data, err)
	}
	a.refreshSearch()
	if len(a.textHits("深层内容")) != 1 || len(a.textHits("根内容")) != 1 {
		t.Fatal("search did not index imported folder")
	}
	fs := a.qaSpace(sp.ID)
	docs, err := fs.Docs()
	if err != nil || len(docs) != 4 {
		t.Fatalf("QA docs = %v, %v", docs, err)
	}
	if _, err := fs.Page(alias + "/Sub/Deep/深层.md"); err != nil {
		t.Fatalf("QA nested page: %v", err)
	}
	if _, err := fs.Page("Sibling.md"); err == nil {
		t.Fatal("QA kept flat path after import")
	}

	loaded, err := New(a.cfg)
	if err != nil {
		t.Fatal(err)
	}
	loadedSp := loaded.state.Get(sp.ID)
	if loadedSp == nil || loadedSp.ExternalDirs[alias] != dir || loadedSp.ExternalFiles[alias+"/Sub/Deep/深层.md"] != deepFile {
		t.Fatalf("reloaded external space = %+v", loadedSp)
	}
	if vault.Find(loaded.tree, alias+"/Sub/Deep/深层.md") == nil {
		t.Fatalf("reloaded tree = %+v", loaded.tree)
	}

	a.forgetExternal(sp, alias+"/Sibling.md")
	if _, ok := sp.ExternalFiles[alias+"/Sibling.md"]; !ok {
		t.Fatal("per-file remove deleted a file inside an imported folder")
	}
	// Renaming a document inside the imported folder keeps its virtual folder
	// path and moves references; the file on disk follows too.
	a.renameIn(sp, a.doc.rel)
	a.newName = "首页改名"
	a.commitRename()
	renamedHome := filepath.Join(dir, "首页改名.md")
	if a.doc.rel != alias+"/首页改名.md" || a.doc.fullPath() != renamedHome || !sp.IsPinned(alias+"/首页改名.md") {
		t.Fatalf("nested rename: rel=%q full=%q pins=%v", a.doc.rel, a.doc.fullPath(), sp.Pins)
	}
	if _, ok := sp.ExternalFiles[alias+"/首页.md"]; ok {
		t.Fatal("old nested key survived rename")
	}
	if _, err := os.Stat(renamedHome); err != nil {
		t.Fatal("renamed disk file missing", err)
	}
	tt.Frame()
	if err := tt.RightClick(alias); err != nil {
		t.Fatal(err)
	}
	if err := uitest.ChooseMenuItem(tt, "移除导入的文件夹"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(sp.ExternalDirs) != 0 || len(sp.ExternalFiles) != 0 || len(a.tree) != 0 {
		t.Fatalf("remove folder left state: dirs=%v files=%v tree=%v", sp.ExternalDirs, sp.ExternalFiles, a.tree)
	}
	if a.state.IsFavorite(sp.ID, alias+"/Sibling.md") {
		t.Fatal("remove folder left favorite")
	}
	if _, err := os.Stat(deepFile); err != nil {
		t.Fatal("remove folder touched disk file", err)
	}
}

func TestExternalAutoImportFolderOnOpen(t *testing.T) {
	a, _ := newTestApp(t)
	a.setExternalAutoImport(true)
	if !a.prefs.ExternalAutoImport {
		t.Fatal("setting did not turn on")
	}
	raw, err := os.ReadFile(filepath.Join(a.cfg.ConfigDir, "prefs.json"))
	if err != nil || !strings.Contains(string(raw), `"externalAutoImport": true`) {
		t.Fatalf("prefs.json = %s, %v", raw, err)
	}
	regular := a.state.ActiveSpace()
	dir := externalDir(t)
	aFile := externalDoc(t, dir, "A.md", "# A\n\nAlpha\n")
	bFile := externalDoc(t, dir, "Sub/B.md", "# B\n\nBeta\n")
	externalDoc(t, dir, "skip.txt", "not a doc")
	if !a.openSystemFile(aFile) {
		t.Fatal("open A")
	}
	sp := a.doc.space
	if !sp.IsExternal() || len(sp.ExternalDirs) != 1 {
		t.Fatalf("auto import state: %+v", sp)
	}
	alias := ""
	for name, root := range sp.ExternalDirs {
		if root == dir {
			alias = name
		}
	}
	if alias == "" || a.doc.rel != alias+"/A.md" || len(sp.ExternalFiles) != 2 {
		t.Fatalf("auto import did not import folder: rel=%q files=%v", a.doc.rel, sp.ExternalFiles)
	}
	if _, ok := sp.ExternalFiles[alias+"/Sub/B.md"]; !ok {
		t.Fatalf("sibling not imported: %v", sp.ExternalFiles)
	}
	if !a.openSystemFile(bFile) || a.doc.rel != alias+"/Sub/B.md" || len(sp.ExternalDirs) != 1 {
		t.Fatalf("reopening inside imported folder: rel=%q dirs=%v", a.doc.rel, sp.ExternalDirs)
	}
	if !sp.IsExpanded(alias) || !sp.IsExpanded(alias+"/Sub") {
		t.Fatalf("opened folder path not expanded: %v", sp.Expanded)
	}

	if err := vault.Write(regular.Root, "Regular.md", "# Regular\n"); err != nil {
		t.Fatal(err)
	}
	regularFile := filepath.Join(regular.Root, "Regular.md")
	if !a.openSystemFile(regularFile) {
		t.Fatal("open regular")
	}
	if a.doc.space != regular || a.doc.rel != "Regular.md" {
		t.Fatalf("regular space file opened in external: space=%s rel=%q", a.doc.space.ID, a.doc.rel)
	}

	a.setExternalAutoImport(false)
	other := externalDir(t)
	cFile := externalDoc(t, other, "C.md", "# C\n")
	if !a.openSystemFile(cFile) {
		t.Fatal("open C")
	}
	ext := a.doc.space
	if !ext.IsExternal() || len(ext.ExternalDirs) != 1 || a.doc.rel != "C.md" {
		t.Fatalf("disabled auto import still imported folder: rel=%q dirs=%v", a.doc.rel, ext.ExternalDirs)
	}
	if ext.ExternalFiles["C.md"] != cFile {
		t.Fatalf("flat registration missing: %v", ext.ExternalFiles)
	}
}

func TestExternalImportedFolderWatchSync(t *testing.T) {
	a, tt, w := watchApp(t)
	dir := externalDir(t)
	aFile := externalDoc(t, dir, "A.md", "# A")
	bFile := externalDoc(t, dir, "Sub/B.md", "# B")
	if !a.openSystemFile(aFile) {
		t.Fatal("open")
	}
	sp := a.doc.space
	alias, _, err := a.importExternalDir(sp, dir, aFile)
	if err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	changed := w.changed[dir]
	if changed == nil {
		t.Fatalf("imported folder not watched: %v", w.changed)
	}
	if w.changed[aFile] != nil {
		t.Fatal("nested document still watched as a single file")
	}
	a.open(alias + "/Sub/B.md")
	if a.doc.rel != alias+"/Sub/B.md" {
		t.Fatalf("open nested doc rel = %q", a.doc.rel)
	}
	a.toggleFavorite(sp, alias+"/Sub/B.md")
	tt.Frame()

	cFile := externalDoc(t, dir, "C.md", "# C")
	changed([]mygo.FileEvent{{Op: mygo.FileCreate, Path: "C.md"}})
	tt.Frame()
	if sp.ExternalFiles[alias+"/C.md"] != cFile {
		t.Fatalf("new file not synced: %v", sp.ExternalFiles)
	}

	renamed := filepath.Join(dir, "Sub", "Renamed.md")
	if err := os.Rename(bFile, renamed); err != nil {
		t.Fatal(err)
	}
	changed([]mygo.FileEvent{{Op: mygo.FileRename, OldPath: "Sub/B.md", Path: "Sub/Renamed.md"}})
	tt.Frame()
	if _, ok := sp.ExternalFiles[alias+"/Sub/B.md"]; ok {
		t.Fatalf("old name kept: %v", sp.ExternalFiles)
	}
	if sp.ExternalFiles[alias+"/Sub/Renamed.md"] != renamed {
		t.Fatalf("renamed file path = %q", sp.ExternalFiles[alias+"/Sub/Renamed.md"])
	}
	if a.doc.rel != alias+"/Sub/Renamed.md" {
		t.Fatalf("open doc did not follow rename: %q", a.doc.rel)
	}
	if !a.state.IsFavorite(sp.ID, alias+"/Sub/Renamed.md") || a.state.IsFavorite(sp.ID, alias+"/Sub/B.md") {
		t.Fatal("favorite did not follow rename")
	}

	if err := os.Remove(cFile); err != nil {
		t.Fatal(err)
	}
	changed([]mygo.FileEvent{{Op: mygo.FileRemove, Path: "C.md"}})
	tt.Frame()
	if _, ok := sp.ExternalFiles[alias+"/C.md"]; ok {
		t.Fatalf("removed file kept: %v", sp.ExternalFiles)
	}
}

func TestExternalAutoImportSettingsToggle(t *testing.T) {
	a, tt := newTestApp(t)
	dir := externalDir(t)
	f := externalDoc(t, dir, "E.md", "# E")
	a.openSystemFile(f)
	tt.Frame()
	a.openSettings(tabSpaces)
	tt.Frame()
	scrollSettingsTo(t, tt, "打开外部文件时导入所在文件夹")
	if err := tt.Click("打开外部文件时导入所在文件夹"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.prefs.ExternalAutoImport {
		t.Fatal("settings toggle did not enable auto import")
	}
	if err := tt.Click("打开外部文件时导入所在文件夹"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.prefs.ExternalAutoImport {
		t.Fatal("settings toggle did not disable auto import")
	}
}

func TestExternalFolderSnapshot(t *testing.T) {
	dir := snapshotDir(t, "set ARCMD_SNAPSHOT for external folder snapshot")
	for _, size := range []struct {
		name string
		w, h int
		dark bool
	}{
		{"external-folder", 1240, 800, false},
		{"external-folder-dark", 1240, 800, true},
		{"external-settings-auto-import", 1240, 800, false},
	} {
		t.Run(size.name, func(t *testing.T) {
			a, tt := newTestApp(t)
			root := externalDir(t)
			home := externalDoc(t, root, "首页.md", "# 项目首页\n\n从文件夹导入的文档会显示在同一个文件夹下。\n\n## 本周\n\n- 完成导入功能\n- 补齐目录监听\n")
			externalDoc(t, root, "Sub/子文档.md", "# 子文档\n\n嵌套文件夹里的文档。\n")
			externalDoc(t, root, "Sub/Deep/深层.md", "# 深层文档\n")
			externalDoc(t, root, "Sibling.md", "# 兄弟文档\n")
			a.openSystemFile(home)
			sp := a.doc.space
			alias, _, err := a.importExternalDir(sp, root, home)
			if err != nil {
				t.Fatal(err)
			}
			a.expandExternalRel(sp, alias+"/Sub/子文档.md")
			a.open(alias + "/Sub/子文档.md")
			if size.name == "external-settings-auto-import" {
				a.setExternalAutoImport(true)
				a.openSettings(tabSpaces)
				tt.Frame()
				scrollSettingsTo(t, tt, "打开外部文件时导入所在文件夹")
			}
			tt.Resize(float32(size.w), float32(size.h))
			tt.SetDark(size.dark)
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			tt.Frame()
			savePNG(t, filepath.Join(dir, size.name+".png"), tt)
		})
	}
}

func TestExternalImportAbsorbsFlatFilesFromSameRoot(t *testing.T) {
	a, _ := newTestApp(t)
	root := externalDir(t)
	aFile := externalDoc(t, root, "A.md", "# A\n")
	bFile := externalDoc(t, root, "Sub/B.md", "# B\n")
	externalDoc(t, root, "Sub/Deep/C.md", "# C\n")
	if !a.openSystemFile(aFile) {
		t.Fatal("open A")
	}
	sp := a.doc.space
	// A stays open in the background through its pin; B is the active dirty
	// favorite.
	a.togglePin(sp, "A.md")
	if !a.openSystemFile(bFile) {
		t.Fatal("open B")
	}
	if len(sp.ExternalFiles) != 2 || len(sp.ExternalDirs) != 0 {
		t.Fatalf("initial external state: files=%v dirs=%v", sp.ExternalFiles, sp.ExternalDirs)
	}
	a.toggleFavorite(sp, "B.md")
	a.doc.ed.ReplaceText(nil, "未保存 ")
	if a.residentDocument(sp.ID, "A.md") == nil {
		t.Fatal("pinned flat document was not kept open")
	}
	alias, _, err := a.importExternalDir(sp, root, bFile)
	if err != nil {
		t.Fatal(err)
	}
	if alias == "" || len(sp.ExternalDirs) != 1 || len(sp.ExternalFiles) != 3 {
		t.Fatalf("absorbed state: alias=%q dirs=%v files=%v", alias, sp.ExternalDirs, sp.ExternalFiles)
	}
	if _, ok := sp.ExternalFiles["A.md"]; ok {
		t.Fatal("flat A entry survived folder import")
	}
	if _, ok := sp.ExternalFiles["B.md"]; ok {
		t.Fatal("flat B entry survived folder import")
	}
	for key, want := range map[string]string{
		alias + "/A.md":          aFile,
		alias + "/Sub/B.md":      bFile,
		alias + "/Sub/Deep/C.md": filepath.Join(root, "Sub", "Deep", "C.md"),
	} {
		if sp.ExternalFiles[key] != want {
			t.Fatalf("ExternalFiles[%q] = %q, want %q (%v)", key, sp.ExternalFiles[key], want, sp.ExternalFiles)
		}
	}
	if a.doc.rel != alias+"/Sub/B.md" || a.doc.fullPath() != bFile || !a.doc.dirty() {
		t.Fatalf("active doc after absorption: rel=%q full=%q dirty=%v", a.doc.rel, a.doc.fullPath(), a.doc.dirty())
	}
	if !sp.IsExpanded(alias) || !sp.IsExpanded(alias+"/Sub") {
		t.Fatalf("absorbed folder path not expanded: %v", sp.Expanded)
	}
	if !sp.IsPinned(alias+"/A.md") || sp.IsPinned("A.md") {
		t.Fatalf("pin did not follow absorption: pins=%v", sp.Pins)
	}
	if !a.state.IsFavorite(sp.ID, alias+"/Sub/B.md") || a.state.IsFavorite(sp.ID, "B.md") {
		t.Fatalf("favorite did not follow absorption: %v", a.state.Favorites)
	}
	kept := a.residentDocument(sp.ID, alias+"/A.md")
	if kept == nil || kept.fullPath() != aFile {
		t.Fatal("pinned document did not follow absorption")
	}
	if !a.flush() {
		t.Fatal("flush")
	}
	if data, err := os.ReadFile(bFile); err != nil || !strings.Contains(string(data), "未保存") {
		t.Fatalf("dirty doc edits lost: %s %v", data, err)
	}
}

func TestExternalAutoImportMergesNestedFolder(t *testing.T) {
	a, _ := newTestApp(t)
	a.setExternalAutoImport(true)
	root := externalDir(t)
	aFile := externalDoc(t, root, "A.md", "# A\n")
	bFile := externalDoc(t, root, "Sub/B.md", "# B\n")
	cFile := externalDoc(t, root, "Sub/Deep/C.md", "# C\n")
	if !a.openSystemFile(bFile) {
		t.Fatal("open B")
	}
	sp := a.doc.space
	subAlias := ""
	for name, dir := range sp.ExternalDirs {
		if dir == filepath.Join(root, "Sub") {
			subAlias = name
		}
	}
	if subAlias == "" || len(sp.ExternalDirs) != 1 || len(sp.ExternalFiles) != 2 {
		t.Fatalf("first nested import: dirs=%v files=%v", sp.ExternalDirs, sp.ExternalFiles)
	}
	a.toggleFavorite(sp, subAlias+"/B.md")

	if !a.openSystemFile(aFile) {
		t.Fatal("open A")
	}
	alias := ""
	for name, dir := range sp.ExternalDirs {
		if dir == root {
			alias = name
		}
	}
	if alias == "" || len(sp.ExternalDirs) != 1 {
		t.Fatalf("parent import did not merge nested folder: dirs=%v", sp.ExternalDirs)
	}
	if len(sp.ExternalFiles) != 3 {
		t.Fatalf("merged files = %v", sp.ExternalFiles)
	}
	for _, old := range []string{subAlias + "/B.md", subAlias + "/Deep/C.md"} {
		if _, ok := sp.ExternalFiles[old]; ok {
			t.Fatalf("old nested key %q survived merge: %v", old, sp.ExternalFiles)
		}
	}
	for key, want := range map[string]string{
		alias + "/A.md":          aFile,
		alias + "/Sub/B.md":      bFile,
		alias + "/Sub/Deep/C.md": cFile,
	} {
		if sp.ExternalFiles[key] != want {
			t.Fatalf("ExternalFiles[%q] = %q, want %q (%v)", key, sp.ExternalFiles[key], want, sp.ExternalFiles)
		}
	}
	if a.doc.rel != alias+"/A.md" || !sp.IsExpanded(alias) || !sp.IsExpanded(alias+"/Sub") {
		t.Fatalf("merged active doc/path: rel=%q expanded=%v", a.doc.rel, sp.Expanded)
	}
	if !a.state.IsFavorite(sp.ID, alias+"/Sub/B.md") || a.state.IsFavorite(sp.ID, subAlias+"/B.md") {
		t.Fatalf("favorite did not follow merge: %v", a.state.Favorites)
	}
	if node := vault.Find(a.tree, alias); node == nil || !node.Dir || len(node.Children) != 2 {
		t.Fatalf("merged tree = %+v", a.tree)
	}
	if !a.openSystemFile(bFile) || a.doc.rel != alias+"/Sub/B.md" || len(sp.ExternalDirs) != 1 {
		t.Fatalf("reopening after merge: rel=%q dirs=%v", a.doc.rel, sp.ExternalDirs)
	}
	loaded, err := New(a.cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got := loaded.state.Get(sp.ID); got == nil || len(got.ExternalDirs) != 1 || got.ExternalDirs[alias] != root {
		t.Fatalf("reloaded merged dirs = %+v", got)
	}
}

func TestExternalAutoImportWithNilManifestMap(t *testing.T) {
	a, _ := newTestApp(t)
	a.setExternalAutoImport(true)
	firstDir := externalDir(t)
	first := externalDoc(t, firstDir, "First.md", "# First\n")
	if !a.openSystemFile(first) {
		t.Fatal("open first")
	}
	sp := a.doc.space
	alias := ""
	for name, root := range sp.ExternalDirs {
		if root == firstDir {
			alias = name
		}
	}
	a.forgetExternalDir(sp, alias)
	// An external space with no documents omits externalFiles when saved, so
	// reload leaves the manifest map nil.
	sp.ExternalFiles = nil
	secondDir := externalDir(t)
	second := externalDoc(t, secondDir, "Second.md", "# Second\n")
	if !a.openSystemFile(second) {
		t.Fatal("open second")
	}
	if sp.ExternalDirs == nil || len(sp.ExternalDirs) != 1 {
		t.Fatalf("dirs = %v", sp.ExternalDirs)
	}
	secondAlias := ""
	for name, root := range sp.ExternalDirs {
		if root == secondDir {
			secondAlias = name
		}
	}
	if secondAlias == "" || sp.ExternalFiles[secondAlias+"/Second.md"] != second {
		t.Fatalf("files = %v, rel = %q", sp.ExternalFiles, a.doc.rel)
	}
}
