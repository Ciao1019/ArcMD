package dbview

import (
	"testing"

	"github.com/Ciao1019/ArcMD/internal/database"
)

func TestRecordOpenModeUsesGlobalDefault(t *testing.T) {
	view := database.ViewConfig{OpenMode: OpenSidePeek}
	cases := []struct {
		name, global, want string
	}{
		{"view fallback", "", OpenSidePeek},
		{"global side", OpenSidePeek, OpenSidePeek},
		{"global center", OpenCenterPeek, OpenCenterPeek},
		{"global full", OpenFullPage, OpenFullPage},
		{"unrecognized global", "future", OpenSidePeek},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := Options{}
			if tc.global != "" {
				opts.DefaultOpenMode = func() string { return tc.global }
			}
			if got := recordOpenMode(view, opts); got != tc.want {
				t.Fatalf("recordOpenMode(global=%q) = %q, want %q", tc.global, got, tc.want)
			}
		})
	}
	center := database.ViewConfig{OpenMode: OpenCenterPeek}
	if got := recordOpenMode(center, Options{}); got != OpenCenterPeek {
		t.Fatalf("view mode fallback = %q, want center", got)
	}
	called := ""
	setDefaultRecordOpenMode(center, OpenFullPage, nil, Options{OnDefaultOpenMode: func(mode string) { called = mode }})
	if called != OpenFullPage {
		t.Fatalf("global default callback got %q, want full", called)
	}
}
