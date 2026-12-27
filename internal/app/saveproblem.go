package app

import (
	"errors"
	"io/fs"
	"os"
	"runtime"
	"strings"
	"syscall"

	"github.com/Ciao1019/ArcMD/internal/i18n"
)

// saveProblem says why a file could not be written. The strip is over the
// document it is about, so its path is left out.
func saveProblem(err error) string {
	var file *fs.PathError
	var move *os.LinkError
	var code syscall.Errno
	switch {
	case errors.Is(err, syscall.ENOSPC), runtime.GOOS == "windows" && errors.As(err, &code) && (code == 39 || code == 112):
		return i18n.T("磁盘空间不足")
	case runtime.GOOS == "windows" && errors.As(err, &code) && (code == 32 || code == 33):
		return i18n.T("别的程序正在使用这个文件")
	case errors.Is(err, fs.ErrPermission):
		return i18n.T("没有权限写入这个文件")
	case errors.As(err, &move):
		err = move.Err
	case errors.As(err, &file):
		err = file.Err
	}
	return strings.TrimRight(err.Error(), "。.")
}
