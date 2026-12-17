package app

import (
	"os"
	"runtime"
	"strings"
)

func niriCompositor() bool {
	return runtime.GOOS == "linux" && strings.TrimSpace(os.Getenv("NIRI_SOCKET")) != ""
}
