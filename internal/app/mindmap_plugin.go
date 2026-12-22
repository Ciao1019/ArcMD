package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/mindmap"
	"github.com/Ciao1019/ArcMD/internal/plugin"
	"github.com/Ciao1019/ArcMD/internal/prefs"
)

func mindMapDocKey(d *document) string {
	if d == nil || d.space == nil || d.rel == "" {
		return ""
	}
	return d.space.ID + ":" + d.rel
}

// activeMindMapPlugin returns the first enabled installed plugin that declares
// contributes.mindmap with the ui:mindmap permission.
func (a *App) activeMindMapPlugin() *plugin.Installed {
	for _, p := range a.installed {
		if p == nil || !p.Enabled || p.Manifest == nil || p.Manifest.Contributes.MindMap == nil {
			continue
		}
		if !slices.Contains(p.Manifest.Permissions, plugin.PermMindMap) && !slices.Contains(p.Manifest.Permissions, plugin.PermUIPanel) {
			continue
		}
		return p
	}
	return nil
}

func (a *App) mindMapStudioFor(d *document, dark bool) *editor.MindMapStudio {
	p := a.activeMindMapPlugin()
	if p == nil {
		return nil
	}
	mm := p.Manifest.Contributes.MindMap
	cfg := a.pluginConfig(p)

	floatingDock := mm.FloatingDock
	if v, ok := cfg["floatingDock"].(bool); ok {
		floatingDock = v
	}
	quickActions := mm.QuickActions
	if v, ok := cfg["quickActions"].(bool); ok {
		quickActions = v
	}

	structures := make([]editor.MindMapStructureOption, 0, len(mm.Structures))
	structureByID := make(map[string]editor.MindMapStructureOption, len(mm.Structures))
	for _, st := range mm.Structures {
		opt := editor.MindMapStructureOption{
			ID:        st.ID,
			Category:  st.Category,
			Title:     i18n.T(st.Title),
			Layout:    mindmap.LayoutKind(st.Layout),
			NodeShape: mindmap.NodeShape(st.NodeShape),
			Connector: mindmap.ConnectorStyle(st.Connector),
		}
		structures = append(structures, opt)
		structureByID[opt.ID] = opt
	}

	spaceColors := mapBranchPalette(d, dark)
	themes := make([]editor.MindMapThemeOption, 0, len(mm.Themes))
	themeByID := make(map[string]editor.MindMapThemeOption, len(mm.Themes))
	for _, th := range mm.Themes {
		opt := editor.MindMapThemeOption{
			ID:         th.ID,
			Name:       i18n.T(th.Name),
			Mode:       th.Mode,
			MatchSpace: th.MatchSpace,
		}
		if th.MatchSpace {
			opt.PreviewColors = spaceColors
			if len(spaceColors) > 0 {
				opt.PreviewRoot = spaceColors[0]
				opt.HasPreviewRt = true
			}
		} else {
			mt := &mindmap.Theme{ID: th.ID, Name: opt.Name}
			if c, ok := mindmap.ParseHexColor(th.Background); ok {
				mt.HasCanvasBg, mt.CanvasBg = true, c
				opt.HasPreviewBg, opt.PreviewBg = true, c
			}
			if c, ok := mindmap.ParseHexColor(th.Surface); ok {
				mt.HasSurface, mt.Surface = true, c
			}
			if c, ok := mindmap.ParseHexColor(th.Border); ok {
				mt.HasBorder, mt.Border = true, c
			}
			if c, ok := mindmap.ParseHexColor(th.Text); ok {
				mt.HasText, mt.Text = true, c
			}
			if c, ok := mindmap.ParseHexColor(th.TextMuted); ok {
				mt.HasTextMuted, mt.TextMuted = true, c
			}
			if c, ok := mindmap.ParseHexColor(th.Accent); ok {
				mt.HasAccent, mt.Accent = true, c
			}
			if c, ok := mindmap.ParseHexColor(th.RootFill); ok {
				mt.HasRootFill, mt.RootFill = true, c
				opt.HasPreviewRt, opt.PreviewRoot = true, c
			}
			if c, ok := mindmap.ParseHexColor(th.RootText); ok {
				mt.HasRootText, mt.RootText = true, c
			}
			for _, hx := range th.BranchColors {
				if c, ok := mindmap.ParseHexColor(hx); ok {
					mt.BranchColors = append(mt.BranchColors, c)
					opt.PreviewColors = append(opt.PreviewColors, c)
				}
			}
			if !opt.HasPreviewRt && len(opt.PreviewColors) > 0 {
				opt.HasPreviewRt, opt.PreviewRoot = true, opt.PreviewColors[0]
			}
			opt.Theme = mt
		}
		themes = append(themes, opt)
		themeByID[opt.ID] = opt
	}

	spacings := make([]editor.MindMapSpacingOption, 0, len(mm.Spacings))
	spacingByID := make(map[string]editor.MindMapSpacingOption, len(mm.Spacings))
	for _, sp := range mm.Spacings {
		sx, sy := float32(sp.ScaleX), float32(sp.ScaleY)
		if sx <= 0 {
			sx = 1
		}
		if sy <= 0 {
			sy = 1
		}
		opt := editor.MindMapSpacingOption{
			ID:     sp.ID,
			Label:  i18n.T(sp.Label),
			ScaleX: sx,
			ScaleY: sy,
		}
		spacings = append(spacings, opt)
		spacingByID[opt.ID] = opt
	}

	defaultStructure := mm.DefaultLayout
	if sVal, ok := cfg["defaultLayout"].(string); ok && sVal != "" {
		if _, exists := structureByID[sVal]; exists {
			defaultStructure = sVal
		}
	}
	if defaultStructure == "" && len(structures) > 0 {
		defaultStructure = structures[0].ID
	}

	defaultTheme := mm.DefaultTheme
	if sVal, ok := cfg["defaultTheme"].(string); ok && sVal != "" {
		if _, exists := themeByID[sVal]; exists {
			defaultTheme = sVal
		}
	}
	if defaultTheme == "" && len(themes) > 0 {
		defaultTheme = themes[0].ID
	}

	defaultSpacing := mm.DefaultSpacing
	if sVal, ok := cfg["defaultSpacing"].(string); ok && sVal != "" {
		if _, exists := spacingByID[sVal]; exists {
			defaultSpacing = sVal
		}
	}
	if defaultSpacing == "" && len(spacings) > 0 {
		defaultSpacing = spacings[0].ID
	}

	docKey := mindMapDocKey(d)
	activeStruct := a.prefs.MindMapStructure
	activeTheme := a.prefs.MindMapTheme
	activeSpacing := a.prefs.MindMapSpacing
	activeMono := a.prefs.MindMapMonochrome
	activeLineWidth := a.prefs.MindMapLineWidth
	if a.prefs.MindMapRememberByDoc && docKey != "" && a.prefs.MindMapDocLayouts != nil {
		if saved, ok := a.prefs.MindMapDocLayouts[docKey]; ok {
			if saved.Structure != "" {
				activeStruct = saved.Structure
			}
			if saved.Theme != "" {
				activeTheme = saved.Theme
			}
			if saved.Spacing != "" {
				activeSpacing = saved.Spacing
			}
			activeMono = saved.Monochrome
			if saved.LineWidth != "" {
				activeLineWidth = saved.LineWidth
			}
		}
	}
	if activeLineWidth == "" {
		activeLineWidth = "normal"
	}
	if _, ok := structureByID[activeStruct]; !ok {
		// Fall back to a structure that matches MindMapBothSides if configured.
		activeStruct = defaultStructure
		if a.prefs.MindMapBothSides {
			for _, opt := range structures {
				if opt.Layout == mindmap.LayoutMindMap {
					activeStruct = opt.ID
					break
				}
			}
		}
	}
	if _, ok := themeByID[activeTheme]; !ok {
		activeTheme = defaultTheme
	}
	if _, ok := spacingByID[activeSpacing]; !ok {
		activeSpacing = defaultSpacing
	}

	studio := &editor.MindMapStudio{
		PluginID:        p.Manifest.ID,
		PluginName:      i18n.T(p.Manifest.Name),
		FloatingDock:    floatingDock,
		QuickActions:    quickActions,
		Structures:      structures,
		Themes:          themes,
		Spacings:        spacings,
		ActiveStructure: activeStruct,
		ActiveTheme:     activeTheme,
		ActiveSpacing:   activeSpacing,
		Monochrome:      activeMono,
		LineWidth:       activeLineWidth,
		RememberByDoc:   a.prefs.MindMapRememberByDoc,
	}

	saveDocSnapshot := func() {
		if !a.prefs.MindMapRememberByDoc || docKey == "" {
			return
		}
		if a.prefs.MindMapDocLayouts == nil {
			a.prefs.MindMapDocLayouts = map[string]prefs.MindMapSavedLayout{}
		}
		headingsOnly := false
		if d != nil && d.mindMap != nil {
			headingsOnly = d.mindMap.HeadingsOnly()
		}
		a.prefs.MindMapDocLayouts[docKey] = prefs.MindMapSavedLayout{
			Structure:    studio.ActiveStructure,
			Theme:        studio.ActiveTheme,
			Spacing:      studio.ActiveSpacing,
			Monochrome:   studio.Monochrome,
			LineWidth:    studio.LineWidth,
			HeadingsOnly: headingsOnly,
		}
	}

	studio.OnSelectStructure = func(id string) {
		opt, ok := structureByID[id]
		if !ok {
			return
		}
		studio.ActiveStructure = id
		a.prefs.MindMapStructure = id
		a.prefs.MindMapBothSides = opt.Layout == mindmap.LayoutMindMap
		saveDocSnapshot()
		a.savePrefs()
		a.modelChanged()
	}

	studio.OnSelectTheme = func(id string) {
		if _, ok := themeByID[id]; !ok {
			return
		}
		studio.ActiveTheme = id
		a.prefs.MindMapTheme = id
		saveDocSnapshot()
		a.savePrefs()
		a.modelChanged()
	}

	studio.OnSelectSpacing = func(id string) {
		if _, ok := spacingByID[id]; !ok {
			return
		}
		studio.ActiveSpacing = id
		a.prefs.MindMapSpacing = id
		saveDocSnapshot()
		a.savePrefs()
		a.modelChanged()
	}

	studio.OnToggleMono = func(on bool) {
		studio.Monochrome = on
		a.prefs.MindMapMonochrome = on
		saveDocSnapshot()
		a.savePrefs()
		a.modelChanged()
	}

	studio.OnSelectLineWidth = func(id string) {
		switch id {
		case "thin", "normal", "thick":
		default:
			id = "normal"
		}
		studio.LineWidth = id
		a.prefs.MindMapLineWidth = id
		saveDocSnapshot()
		a.savePrefs()
		a.modelChanged()
	}

	studio.OnToggleRemember = func(on bool) {
		studio.RememberByDoc = on
		a.prefs.MindMapRememberByDoc = on
		if on {
			saveDocSnapshot()
		}
		a.savePrefs()
		a.modelChanged()
	}

	studio.OnResetLayout = func() {
		studio.ActiveStructure = defaultStructure
		studio.ActiveTheme = defaultTheme
		studio.ActiveSpacing = defaultSpacing
		studio.Monochrome = false
		studio.LineWidth = "normal"
		a.prefs.MindMapStructure = defaultStructure
		a.prefs.MindMapTheme = defaultTheme
		a.prefs.MindMapSpacing = defaultSpacing
		a.prefs.MindMapMonochrome = false
		a.prefs.MindMapLineWidth = "normal"
		if opt, ok := structureByID[defaultStructure]; ok {
			a.prefs.MindMapBothSides = opt.Layout == mindmap.LayoutMindMap
		}
		if docKey != "" && a.prefs.MindMapDocLayouts != nil {
			delete(a.prefs.MindMapDocLayouts, docKey)
		}
		a.savePrefs()
		a.modelChanged()
	}

	return studio
}

// syncStructureForBothSides keeps MindMapStructure aligned when the top-bar
// single/two-sided toggle is clicked while a MindMap Studio plugin is enabled.
func (a *App) syncStructureForBothSides(d *document, both bool) {
	p := a.activeMindMapPlugin()
	if p == nil {
		return
	}
	mm := p.Manifest.Contributes.MindMap
	if mm == nil || len(mm.Structures) == 0 {
		return
	}
	curID := a.prefs.MindMapStructure
	docKey := mindMapDocKey(d)
	if a.prefs.MindMapRememberByDoc && docKey != "" && a.prefs.MindMapDocLayouts != nil {
		if saved, ok := a.prefs.MindMapDocLayouts[docKey]; ok && saved.Structure != "" {
			curID = saved.Structure
		}
	}
	curShape, curConn := "rect", "ortho"
	for _, st := range mm.Structures {
		if st.ID == curID {
			curShape, curConn = st.NodeShape, st.Connector
			if (both && st.Layout == "mindmap") || (!both && st.Layout != "mindmap") {
				return
			}
			break
		}
	}
	wantLayout := "logic-right"
	if both {
		wantLayout = "mindmap"
	}
	bestID := ""
	for _, st := range mm.Structures {
		if st.Layout == wantLayout {
			if bestID == "" {
				bestID = st.ID
			}
			if st.NodeShape == curShape && st.Connector == curConn {
				bestID = st.ID
				break
			}
		}
	}
	if bestID != "" {
		a.prefs.MindMapStructure = bestID
		if a.prefs.MindMapRememberByDoc && docKey != "" {
			if a.prefs.MindMapDocLayouts == nil {
				a.prefs.MindMapDocLayouts = map[string]prefs.MindMapSavedLayout{}
			}
			saved := a.prefs.MindMapDocLayouts[docKey]
			saved.Structure = bestID
			a.prefs.MindMapDocLayouts[docKey] = saved
		}
	}
}

// applyPluginMindMapData applies structured mind-map directives returned by a
// WASM plugin command under Response.Data["mindmap"].
func (a *App) applyPluginMindMapData(data map[string]any) {
	if len(data) == 0 {
		return
	}
	if open, ok := data["open"].(bool); ok && open && a.doc != nil && a.doc.mindMap == nil {
		a.toggleDocumentMap(a.doc)
	}
	changedPrefs := false
	if sID, ok := data["structure"].(string); ok && strings.TrimSpace(sID) != "" {
		a.prefs.MindMapStructure = strings.TrimSpace(sID)
		a.prefs.MindMapBothSides = strings.HasPrefix(a.prefs.MindMapStructure, "mindmap")
		changedPrefs = true
	}
	if tID, ok := data["theme"].(string); ok && strings.TrimSpace(tID) != "" {
		a.prefs.MindMapTheme = strings.TrimSpace(tID)
		changedPrefs = true
	}
	if spID, ok := data["spacing"].(string); ok && strings.TrimSpace(spID) != "" {
		a.prefs.MindMapSpacing = strings.TrimSpace(spID)
		changedPrefs = true
	}
	if rem, ok := data["rememberByDoc"].(bool); ok {
		a.prefs.MindMapRememberByDoc = rem
		changedPrefs = true
	}
	if a.doc != nil && a.doc.mindMap != nil {
		if ho, ok := data["headingsOnly"].(bool); ok {
			a.doc.mindMap.SetHeadingsOnly(ho)
		}
		if depthNum, ok := data["depth"].(float64); ok {
			a.doc.mindMap.ShowDepth(int(depthNum))
		}
		if z, ok := data["zoom"].(float64); ok && z > 0 {
			a.doc.mindMap.SetZoom(float32(z))
		}
		if fit, ok := data["fit"].(bool); ok && fit {
			a.doc.mindMap.CenterAndFit()
		}
		if a.prefs.MindMapRememberByDoc {
			if docKey := mindMapDocKey(a.doc); docKey != "" {
				if a.prefs.MindMapDocLayouts == nil {
					a.prefs.MindMapDocLayouts = map[string]prefs.MindMapSavedLayout{}
				}
				a.prefs.MindMapDocLayouts[docKey] = prefs.MindMapSavedLayout{
					Structure:    a.prefs.MindMapStructure,
					Theme:        a.prefs.MindMapTheme,
					Spacing:      a.prefs.MindMapSpacing,
					HeadingsOnly: a.doc.mindMap.HeadingsOnly(),
				}
				changedPrefs = true
			}
		}
		a.doc.mindMap.SetStudio(a.mindMapStudioFor(a.doc, a.paperDark))
	}
	if changedPrefs {
		a.savePrefs()
	}
	a.modelChanged()
}

func (a *App) mindMapStudioStateKey(d *document, dark bool) string {
	p := a.activeMindMapPlugin()
	if p == nil {
		return ""
	}
	cfg := a.pluginConfig(p)
	cfgDock, _ := cfg["floatingDock"].(bool)
	cfgQuick, _ := cfg["quickActions"].(bool)
	docKey := mindMapDocKey(d)
	var saved prefs.MindMapSavedLayout
	if a.prefs.MindMapRememberByDoc && docKey != "" && a.prefs.MindMapDocLayouts != nil {
		saved = a.prefs.MindMapDocLayouts[docKey]
	}
	return fmt.Sprintf("%s|%s|%t|%t|%t|%s|%s|%s|%t|%s|%t|%s|%s|%s|%t|%s",
		p.Manifest.ID, p.Manifest.Version, dark, cfgDock, cfgQuick,
		a.prefs.MindMapStructure, a.prefs.MindMapTheme, a.prefs.MindMapSpacing,
		a.prefs.MindMapMonochrome, a.prefs.MindMapLineWidth,
		a.prefs.MindMapRememberByDoc, saved.Structure, saved.Theme, saved.Spacing, saved.Monochrome, saved.LineWidth)
}
