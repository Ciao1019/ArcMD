package i18n

import "testing"

func TestMindMapStudioTranslations(t *testing.T) {
	defer SetLanguage("zh-Hans")

	cases := []struct {
		zh     string
		en     string
		zhHant string
	}{
		{"思维导图工作室", "Mind Map Studio", "心智圖工作室"},
		{"鱼骨图", "Fishbone", "魚骨圖"},
		{"树状图", "Tree Chart", "樹狀圖"},
		{"彩虹分支", "Rainbow", "彩虹分支"},
		{"统一主色", "Monochrome", "統一主色"},
		{"连线粗细", "Line Width", "連線粗細"},
		{"搜索导图节点", "Search Mind Map Nodes", "搜尋心智圖節點"},
		{"按文档记住当前布局", "Remember layout per document", "依文件記住目前佈局"},
		{"鱼骨图 · 胶囊 · 曲线", "Fishbone · Pill · Curve", "魚骨圖 · 膠囊 · 曲線"},
		{"树状图 · 矩形 · 折线", "Tree Chart · Rect · Elbow", "樹狀圖 · 矩形 · 折線"},
	}

	for _, tc := range cases {
		SetLanguage("en")
		if got := T(tc.zh); got != tc.en {
			t.Errorf("en T(%q) = %q; want %q", tc.zh, got, tc.en)
		}
		SetLanguage("zh-TW")
		if got := T(tc.zh); got != tc.zhHant {
			t.Errorf("zh-TW T(%q) = %q; want %q", tc.zh, got, tc.zhHant)
		}
	}
}
