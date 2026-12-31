package app

import (
	"github.com/Ciao1019/ArcMD/internal/svgnative"
	"github.com/egoist/mygo/ui"
)

// parseSVGForDisplay parses an SVG for ArcMD's native renderer.
//
// MyGo draws one still frame: it does not run infinite CSS animations and does
// not evaluate prefers-reduced-motion, so an SVG that starts its content at
// opacity: 0 and reveals it through animation would show up blank. Designers
// write the intended still frame in the reduced-motion fallback, so promote
// those rules to plain rules in the copy handed to MyGo. Browsers still receive
// the original file and animate it normally.
func parseSVGForDisplay(data []byte) (*ui.SVG, error) {
	return ui.ParseSVG(staticReducedMotionSVG(data))
}

// staticReducedMotionSVG keeps the previous package-local entry point used by
// tests and SVG decoding code.
func staticReducedMotionSVG(data []byte) []byte {
	return svgnative.StaticReducedMotion(data)
}
