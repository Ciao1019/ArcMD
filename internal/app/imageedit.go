package app

import (
	"os"
	"path/filepath"

	"github.com/Ciao1019/ArcMD/internal/space"
)

func (a *App) resolveSpaceImageInSpace(sp *space.Space, full string) (relSlash string, ok bool) {
	if sp == nil || sp.IsExternal() || full == "" {
		return "", false
	}
	rootEval := canonicalPath(sp.Root)
	targetEval := canonicalPath(full)
	relToRoot, err := filepath.Rel(rootEval, targetEval)
	if err != nil || !filepath.IsLocal(relToRoot) || relToRoot == "." {
		return "", false
	}
	if info, stErr := os.Lstat(full); stErr != nil || !info.Mode().IsRegular() {
		return "", false
	}
	return filepath.ToSlash(relToRoot), true
}
