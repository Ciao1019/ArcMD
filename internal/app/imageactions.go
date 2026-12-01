package app

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/Ciao1019/ArcMD/internal/bookdoc"
	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/pdfdoc"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// pickReplacementImage retains the document and block identities across the
// native dialog. Switching panes or deleting the block cannot redirect it.
func (a *App) pickReplacementImage(d *document, id, expected string) {
	isPDF := editor.IsPDFURL(expected)
	isHTML := editor.IsHTMLURL(expected)
	isEPUB := editor.IsEPUBURL(expected)
	current := func() bool {
		ed := d.activeRichEditor()
		if d == nil || ed == nil || ed.ReadOnly || d.loadErr != nil || a.residentDocument(d.space.ID, d.rel) != d {
			return false
		}
		for _, leaf := range ed.Doc.Leaves() {
			if leaf.Block.ID == id {
				return leaf.Block.Kind == "image" && leaf.Block.URL == expected
			}
		}
		return false
	}
	if !current() {
		return
	}
	done := func(files []string) {
		if len(files) == 0 || !current() {
			return
		}
		data, err := os.ReadFile(files[0])
		if err == nil {
			switch {
			case isPDF:
				if pdoc, pErr := pdfdoc.OpenBytes(data); pErr != nil {
					err = pErr
				} else {
					pdoc.Close()
				}
			case isHTML || isEPUB:
				if bdoc, bErr := bookdoc.OpenBytes(filepath.Base(files[0]), data); bErr != nil {
					err = bErr
				} else {
					bdoc.Close()
				}
			default:
				_, err = ui.DecodeBitmap(data)
			}
		}
		if err != nil {
			switch {
			case isPDF:
				a.notify("无法使用所选的 PDF。%v", err)
			case isHTML || isEPUB:
				a.notify("无法使用所选的文档。%v", err)
			default:
				a.notify("无法使用所选的图片。%v", err)
			}
			return
		}
		active := a.doc == d
		a.withDocument(d, func() {
			rel, err := a.writeAsset(path.Dir(d.rel), filepath.Base(files[0]), data)
			if err != nil {
				a.notify("替换图片失败。%v", err)
				return
			}
			if d.ed.ReplaceImage(id, expected, rel) && active {
				d.ed.RequestFocus = true
			}
		})
	}
	if a.pickFiles != nil {
		a.pickFiles(done)
		return
	}
	win := a.win
	if win == nil {
		return
	}
	title := i18n.T("重新选择图片")
	filters := []mygo.FileFilter{{Name: i18n.T("图片"), Extensions: imageExtensions}}
	switch {
	case isPDF:
		title = i18n.T("重新选择 PDF")
		filters = []mygo.FileFilter{{Name: "PDF", Extensions: []string{"pdf"}}}
	case isEPUB:
		title = i18n.T("重新选择 EPUB")
		filters = []mygo.FileFilter{{Name: "EPUB", Extensions: []string{"epub"}}}
	case isHTML:
		title = i18n.T("重新选择 HTML")
		filters = []mygo.FileFilter{{Name: "HTML", Extensions: []string{"html", "htm"}}}
	}
	opts := mygo.OpenDialogOptions{Parent: win, Title: title, Filters: filters}
	go func() {
		files, err := mygo.Dialog.Open(opts)
		win.Update(func() {
			if err != nil {
				a.notify("无法选择图片。%v", err)
				return
			}
			done(files)
		})
	}()
}

func (a *App) revealImage(d *document, src string) {
	file, err := d.displayImage(src)
	if err != nil {
		return
	}
	for {
		_, err := os.Stat(file)
		if err == nil {
			if a.revealFile != nil {
				a.revealFile(file)
			} else {
				mygo.Shell.ShowItemInFolder(file)
			}
			return
		}
		if !errors.Is(err, os.ErrNotExist) || filepath.Dir(file) == file {
			a.notify("无法定位图片。%v", err)
			return
		}
		file = filepath.Dir(file)
	}
}

// cropImage keeps the part r of the picture id of d as a new PNG beside
// the document and points the picture at it, as one step of its history.
// The original file stays: other pictures may show it.
func (a *App) cropImage(d *document, id, expected string, r image.Rectangle) {
	ed := d.activeRichEditor()
	if d == nil || ed == nil || ed.ReadOnly || d.loadErr != nil {
		return
	}
	full, err := d.displayImage(expected)
	if err != nil {
		a.notify("无法裁剪这张图片。%v", err)
		return
	}
	data, _, ok := readRegularImageFile(full, maxLocalImageBytes)
	var src image.Image
	if ok {
		src, _, err = image.Decode(bytes.NewReader(data))
	} else {
		err = errors.New("unreadable image")
	}
	if err != nil {
		a.notify("无法裁剪这张图片。%v", err)
		return
	}
	r = r.Intersect(src.Bounds().Sub(src.Bounds().Min)).Add(src.Bounds().Min)
	if r.Empty() {
		return
	}
	cut := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(cut, cut.Bounds(), src, r.Min, draw.Src)
	var out bytes.Buffer
	if err := png.Encode(&out, cut); err != nil {
		a.notify("裁剪图片失败。%v", err)
		return
	}
	name := strings.TrimSuffix(filepath.Base(full), filepath.Ext(full)) + i18n.T("-裁剪.png")
	a.withDocument(d, func() {
		rel, err := a.writeAsset(path.Dir(d.rel), name, out.Bytes())
		if err != nil {
			a.notify("裁剪图片失败。%v", err)
			return
		}
		if active := d.activeRichEditor(); active != nil && !active.ReadOnly {
			active.ReplaceImage(id, expected, rel)
		}
	})
}
