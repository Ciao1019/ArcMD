// Package plugin is ArcMD's extension system: the manifest a plugin ships,
// the marketplace's registry index, installing and enabling plugins, and the
// contract between ArcMD and a plugin's runtime (Host).
//
// Capabilities beyond editing Markdown — AI writing tools above all — are
// meant to come from plugins, downloaded from the marketplace, not from the
// core. Plugins never draw native UI themselves: they contribute commands,
// panels and declarative settings, which ArcMD draws, and answer with edits,
// Markdown and notifications. See docs/plugins.md.
package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// ManifestFile is the name of the manifest at the root of a plugin.
const ManifestFile = "arcmd-plugin.json"

// Runtime is how a plugin's code runs.
type Runtime string

const (
	// RuntimeWASM runs a WebAssembly module (WASI) inside ArcMD's process,
	// sandboxed: the planned default, portable and safe.
	RuntimeWASM Runtime = "wasm"
	// RuntimeProcess runs an executable that speaks JSON-RPC over its
	// standard input and output, as language servers do: for plugins
	// that need a native toolchain or a local model.
	RuntimeProcess Runtime = "process"
)

// Permission is a capability a plugin asks for; the user grants them as
// they install it, and the host refuses calls outside them.
type Permission string

const (
	PermDocumentRead  Permission = "document:read"  // the open document and selection
	PermDocumentWrite Permission = "document:write" // edit the open document
	PermSpaceRead     Permission = "space:read"     // list and read the spaces' files
	PermSpaceWrite    Permission = "space:write"    // create and change files in the spaces
	PermNetwork       Permission = "network"        // reach the network
	PermSecrets       Permission = "secrets"        // keep API keys or credentials in the local secret store
	PermUIPanel       Permission = "ui:panel"       // show a panel of Markdown in the sidebar
	PermMindMap       Permission = "ui:mindmap"     // extend the native Mind Map with structures, themes and floating studio controls
)

// Permissions lists every known permission with what to tell the user.
var Permissions = map[Permission]string{
	PermDocumentRead:  "Read the open document",
	PermDocumentWrite: "Edit the open document",
	PermSpaceRead:     "Read the files of the active space",
	PermSpaceWrite:    "Create and change files in the active space",
	PermNetwork:       "Connect to the internet",
	PermSecrets:       "Store secrets, such as API keys, in the system keychain",
	PermUIPanel:       "Show a panel in the sidebar",
	PermMindMap:       "Extend the Mind Map with structures, themes, and floating controls",
}

// Manifest describes a plugin: arcmd-plugin.json.
type Manifest struct {
	// ID is unique in the marketplace, reverse-DNS style, as
	// "dev.arcmd.ai-writer".
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"` // semantic version, as "1.2.0"
	Description string `json:"description,omitempty"`
	Author      string `json:"author,omitempty"`
	License     string `json:"license,omitempty"` // SPDX identifier
	Homepage    string `json:"homepage,omitempty"`
	Icon        string `json:"icon,omitempty"`
	// Engine is the lowest ArcMD version the plugin works with, as
	// "0.1.0"; "" is any.
	Engine string `json:"engine,omitempty"`
	// Runtime and Main say how to run the plugin: a .wasm module, or an
	// executable, relative to the plugin's folder.
	Runtime     Runtime      `json:"runtime"`
	Main        string       `json:"main"`
	Permissions []Permission `json:"permissions,omitempty"`
	Contributes Contributes  `json:"contributes,omitzero"`
}

// Contributes is what a plugin adds to ArcMD's interface.
type Contributes struct {
	Commands []Command            `json:"commands,omitempty"`
	Menus    []MenuItem           `json:"menus,omitempty"`
	Panels   []Panel              `json:"panels,omitempty"`
	Settings []SettingField       `json:"settings,omitempty"`
	MindMap  *MindMapContribution `json:"mindmap,omitempty"`
}

// MindMapContribution declares native Mind Map Studio extensions contributed by
// a plugin: floating Arc-styled controls, structure presets, themes, and spacing options.
type MindMapContribution struct {
	FloatingDock   bool                 `json:"floatingDock,omitempty"`
	QuickActions   bool                 `json:"quickActions,omitempty"`
	DefaultLayout  string               `json:"defaultLayout,omitempty"`
	DefaultTheme   string               `json:"defaultTheme,omitempty"`
	DefaultSpacing string               `json:"defaultSpacing,omitempty"`
	Structures     []MindMapStructure   `json:"structures,omitempty"`
	Themes         []MindMapThemeSpec   `json:"themes,omitempty"`
	Spacings       []MindMapSpacingSpec `json:"spacings,omitempty"`
}

// MindMapStructure declares one selectable Mind Map layout structure variant.
type MindMapStructure struct {
	ID        string `json:"id"`
	Category  string `json:"category"`  // "mindmap", "logic", "org", "timeline", "fishbone", "tree"
	Title     string `json:"title"`     // display label
	Layout    string `json:"layout"`    // "mindmap", "logic-right", "logic-left", "org-down", "org-up", "timeline", "fishbone", "tree"
	NodeShape string `json:"nodeShape"` // "rect", "pill"
	Connector string `json:"connector"` // "ortho", "rounded", "curve"
}

// MindMapThemeSpec declares a Mind Map color theme / palette preset.
type MindMapThemeSpec struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Mode         string   `json:"mode,omitempty"` // "auto", "light", "dark"
	MatchSpace   bool     `json:"matchSpace,omitempty"`
	Background   string   `json:"background,omitempty"`
	Surface      string   `json:"surface,omitempty"`
	Border       string   `json:"border,omitempty"`
	Text         string   `json:"text,omitempty"`
	TextMuted    string   `json:"textMuted,omitempty"`
	Accent       string   `json:"accent,omitempty"`
	RootFill     string   `json:"rootFill,omitempty"`
	RootText     string   `json:"rootText,omitempty"`
	BranchColors []string `json:"branchColors,omitempty"`
}

// MindMapSpacingSpec declares a spacing density preset for the Mind Map canvas.
type MindMapSpacingSpec struct {
	ID     string  `json:"id"`
	Label  string  `json:"label"`
	ScaleX float64 `json:"scaleX,omitempty"`
	ScaleY float64 `json:"scaleY,omitempty"`
}

const (
	// MenuWhereEditor shows a command in the editor context menu with or without a selection.
	MenuWhereEditor = "editor"
	// MenuWhereEditorSelection shows a command in the editor context menu only when text is selected.
	MenuWhereEditorSelection = "editor/selection"
)

// MenuItem contributes one command entry to a native context menu.
type MenuItem struct {
	Command string `json:"command"`
	Where   string `json:"where"`
	Group   string `json:"group,omitempty"`
}

// KnownMenuWhere reports whether where is supported by this version of ArcMD.
func KnownMenuWhere(where string) bool {
	return where == MenuWhereEditor || where == MenuWhereEditorSelection
}

// UnknownMenuLocations returns unique unsupported menu locations in declaration
// order so installers can warn the user without blocking installation.
func (m *Manifest) UnknownMenuLocations() []string {
	if m == nil {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, item := range m.Contributes.Menus {
		w := strings.TrimSpace(item.Where)
		if w == "" || KnownMenuWhere(w) || seen[w] {
			continue
		}
		seen[w] = true
		out = append(out, w)
	}
	return out
}

// ParseMenuGroup parses a VS Code-style "group@order" specification.
func ParseMenuGroup(spec string) (group string, order int, hasOrder bool) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return "", 0, false
	}
	name, rawOrder, found := strings.Cut(spec, "@")
	name = strings.TrimSpace(name)
	if !found {
		return name, 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(rawOrder))
	if err != nil {
		return name, 0, false
	}
	return name, n, true
}

// Command is an action in the command bar.
type Command struct {
	ID    string `json:"id"` // unique within the plugin
	Title string `json:"title"`
	// When limits where the command shows: "document" while a document
	// is open, "selection" while text is selected, "" always.
	When string `json:"when,omitempty"`
	// Primary marks the plugin's primary quick action button on its card.
	Primary bool `json:"primary,omitempty"`
	// InSettings surfaces this command as a button in the plugin's settings modal.
	InSettings bool `json:"inSettings,omitempty"`
	// Hidden keeps an internal command out of the command palette and overflow menu.
	Hidden bool `json:"hidden,omitempty"`
}

// Panel is a sidebar panel whose content the plugin returns as Markdown.
type Panel struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Icon  string `json:"icon,omitempty"` // a short glyph
}

// SettingField declares one setting control rendered natively by ArcMD.
type SettingField struct {
	ID          string            `json:"id"`
	Title       string            `json:"title"`
	Description string            `json:"description,omitempty"`
	Group       string            `json:"group,omitempty"`
	Type        string            `json:"type"` // "segmented", "select", "string", "secret", "bool", "spaces"
	Placeholder string            `json:"placeholder,omitempty"`
	Default     any               `json:"default,omitempty"`
	Options     []SettingOption   `json:"options,omitempty"`
	Presets     []SettingPreset   `json:"presets,omitempty"`
	When        *SettingCondition `json:"when,omitempty"`
}

// SettingOption is a choice for "segmented" or "select" setting fields.
type SettingOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// SettingPreset fills one or more setting fields from a menu.
type SettingPreset struct {
	Name   string         `json:"name"`
	Value  string         `json:"value,omitempty"`
	Values map[string]any `json:"values,omitempty"`
}

// SettingCondition controls when a setting field is visible.
type SettingCondition struct {
	Field  string `json:"field"`
	Equals any    `json:"equals"`
}

var (
	idPattern      = regexp.MustCompile(`^[a-z0-9]+(?:[.-][a-z0-9]+)*\.[a-z0-9-]+$`)
	versionPattern = regexp.MustCompile(`^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$`)
	localID        = regexp.MustCompile(`^[a-z0-9][a-z0-9-_.]*$`)
	settingID      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-_.]*$`)
	hexColorRe     = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
)

// ParseManifest decodes and validates a manifest.
func ParseManifest(b []byte) (*Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("plugin: manifest: %w", err)
	}
	if err := m.Validate(); err != nil {
		return nil, err
	}
	return &m, nil
}

// Validate reports what is wrong with the manifest, all at once.
func (m *Manifest) Validate() error {
	var errs []error
	bad := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	if !idPattern.MatchString(m.ID) {
		bad("id %q is not reverse-DNS style, as dev.example.plugin", m.ID)
	}
	if strings.TrimSpace(m.Name) == "" {
		bad("name is missing")
	}
	if !versionPattern.MatchString(m.Version) {
		bad("version %q is not a semantic version", m.Version)
	}
	if m.Engine != "" && !versionPattern.MatchString(m.Engine) {
		bad("engine %q is not a semantic version", m.Engine)
	}
	switch m.Runtime {
	case RuntimeWASM:
		if path.Ext(m.Main) != ".wasm" {
			bad("main %q of a wasm plugin must be a .wasm file", m.Main)
		}
	case RuntimeProcess:
	default:
		bad("runtime %q is not %q or %q", m.Runtime, RuntimeWASM, RuntimeProcess)
	}
	if m.Main == "" || path.IsAbs(m.Main) || slices.Contains(strings.Split(m.Main, "/"), "..") {
		bad("main %q must be a path inside the plugin", m.Main)
	}
	for _, p := range m.Permissions {
		if _, ok := Permissions[p]; !ok {
			bad("unknown permission %q", p)
		}
	}
	seen := map[string]bool{}
	for _, c := range m.Contributes.Commands {
		if !localID.MatchString(c.ID) || seen["c:"+c.ID] {
			bad("command id %q is invalid or repeated", c.ID)
		}
		seen["c:"+c.ID] = true
		switch c.When {
		case "", "document", "selection":
		default:
			bad("command %q: when %q is not \"document\" or \"selection\"", c.ID, c.When)
		}
	}
	for _, menu := range m.Contributes.Menus {
		if !seen["c:"+menu.Command] {
			bad("menu %q: unknown command %q", menu.Where, menu.Command)
		}
		if strings.TrimSpace(menu.Where) == "" {
			bad("menu command %q: where is missing", menu.Command)
		}
	}
	for _, p := range m.Contributes.Panels {
		if !localID.MatchString(p.ID) || seen["p:"+p.ID] {
			bad("panel id %q is invalid or repeated", p.ID)
		}
		seen["p:"+p.ID] = true
	}
	if len(m.Contributes.Panels) > 0 && !slices.Contains(m.Permissions, PermUIPanel) {
		bad("panels need the %q permission", PermUIPanel)
	}
	for _, s := range m.Contributes.Settings {
		if !settingID.MatchString(s.ID) || seen["s:"+s.ID] {
			bad("setting id %q is invalid or repeated", s.ID)
		}
		seen["s:"+s.ID] = true
		if strings.TrimSpace(s.Title) == "" {
			bad("setting %q: title is missing", s.ID)
		}
		switch s.Type {
		case "segmented", "select":
			if len(s.Options) == 0 {
				bad("setting %q: options are required for %s", s.ID, s.Type)
			}
			for _, o := range s.Options {
				if strings.TrimSpace(o.Value) == "" || strings.TrimSpace(o.Label) == "" {
					bad("setting %q: option value and label must be non-empty", s.ID)
				}
			}
		case "string", "bool", "spaces":
		case "secret":
			if !slices.Contains(m.Permissions, PermSecrets) {
				bad("secret setting %q needs the %q permission", s.ID, PermSecrets)
			}
		default:
			bad("setting %q: unsupported type %q", s.ID, s.Type)
		}
		if s.When != nil && strings.TrimSpace(s.When.Field) == "" {
			bad("setting %q: when.field is missing", s.ID)
		}
	}
	if mm := m.Contributes.MindMap; mm != nil {
		if !slices.Contains(m.Permissions, PermMindMap) && !slices.Contains(m.Permissions, PermUIPanel) {
			bad("mindmap contribution needs the %q or %q permission", PermMindMap, PermUIPanel)
		}
		for _, st := range mm.Structures {
			if !localID.MatchString(st.ID) || seen["mm:s:"+st.ID] {
				bad("mindmap structure id %q is invalid or repeated", st.ID)
			}
			seen["mm:s:"+st.ID] = true
			switch st.Category {
			case "mindmap", "logic", "org", "timeline", "fishbone", "tree":
			default:
				bad("mindmap structure %q: invalid category %q", st.ID, st.Category)
			}
			switch st.Layout {
			case "mindmap", "logic-right", "logic-left", "org-down", "org-up", "timeline", "fishbone", "tree":
			default:
				bad("mindmap structure %q: invalid layout %q", st.ID, st.Layout)
			}
			switch st.NodeShape {
			case "rect", "pill":
			default:
				bad("mindmap structure %q: invalid nodeShape %q", st.ID, st.NodeShape)
			}
			switch st.Connector {
			case "ortho", "rounded", "curve":
			default:
				bad("mindmap structure %q: invalid connector %q", st.ID, st.Connector)
			}
		}
		for _, th := range mm.Themes {
			if !localID.MatchString(th.ID) || seen["mm:t:"+th.ID] {
				bad("mindmap theme id %q is invalid or repeated", th.ID)
			}
			seen["mm:t:"+th.ID] = true
			if strings.TrimSpace(th.Name) == "" {
				bad("mindmap theme %q: name is missing", th.ID)
			}
			switch th.Mode {
			case "", "auto", "light", "dark":
			default:
				bad("mindmap theme %q: invalid mode %q", th.ID, th.Mode)
			}
			for _, hex := range []string{th.Background, th.Surface, th.Border, th.Text, th.TextMuted, th.Accent, th.RootFill, th.RootText} {
				if hex != "" && !hexColorRe.MatchString(hex) {
					bad("mindmap theme %q: invalid hex color %q", th.ID, hex)
				}
			}
			for _, hex := range th.BranchColors {
				if !hexColorRe.MatchString(hex) {
					bad("mindmap theme %q: invalid branch color %q", th.ID, hex)
				}
			}
		}
		for _, sp := range mm.Spacings {
			if !localID.MatchString(sp.ID) || seen["mm:p:"+sp.ID] {
				bad("mindmap spacing id %q is invalid or repeated", sp.ID)
			}
			seen["mm:p:"+sp.ID] = true
			if strings.TrimSpace(sp.Label) == "" {
				bad("mindmap spacing %q: label is missing", sp.ID)
			}
			if sp.ScaleX != 0 && (sp.ScaleX < 0.4 || sp.ScaleX > 2.5) {
				bad("mindmap spacing %q: scaleX %v out of range [0.4, 2.5]", sp.ID, sp.ScaleX)
			}
			if sp.ScaleY != 0 && (sp.ScaleY < 0.4 || sp.ScaleY > 2.5) {
				bad("mindmap spacing %q: scaleY %v out of range [0.4, 2.5]", sp.ID, sp.ScaleY)
			}
		}
		if mm.DefaultLayout != "" && len(mm.Structures) > 0 && !seen["mm:s:"+mm.DefaultLayout] {
			bad("mindmap defaultLayout %q is not declared in structures", mm.DefaultLayout)
		}
		if mm.DefaultTheme != "" && len(mm.Themes) > 0 && !seen["mm:t:"+mm.DefaultTheme] {
			bad("mindmap defaultTheme %q is not declared in themes", mm.DefaultTheme)
		}
		if mm.DefaultSpacing != "" && len(mm.Spacings) > 0 && !seen["mm:p:"+mm.DefaultSpacing] {
			bad("mindmap defaultSpacing %q is not declared in spacings", mm.DefaultSpacing)
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("plugin: invalid manifest: %w", errors.Join(errs...))
	}
	return nil
}
