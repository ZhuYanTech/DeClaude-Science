package shell

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/js"
)

// Only wrap static strings in presentation properties and known UI constants.
// Never evaluate expressions or translate text read from a data object.
// The parser's literal slices point into its input. Indexing them by their
// first byte preserves every other byte (including comments and source maps).
const templateCaption = -1

type captions struct {
	marks     map[*byte]int
	constants []string
	tooltips  []string
}

// The pinned UI also stores some descriptions in module constants outside
// JSX. Only these bindings can supply a caption, and only for cataloged text.
var captionConstants = map[string][]string{
	"CapabilitiesPage":          {"Ln", "ga", "Wn", "Al", "Ml", "Co", "Od", "Kd", "qd", "ba"},
	"ControlPanelModal":         {"Ks", "qr", "Jr", "jo", "No", "So", "To", "Po", "Oo", "Hs", "Vs", "Xs", "Zs", "Js", "Vo"},
	"HtmlPreview":               {"qe"},
	"OnboardingFlow":            {"Fc", "nl"},
	"OrgNetworkAllowlistBanner": {"d", "i"},
	"GenomePreview":             {"I"},
	"ProvenancePane":            {"re"},
	"PermissionsWidgetCard":     {"ee"},
	"primitives":                {"x"},
	"index-hy9frvzd": {"h9t", "Z3e", "Q3e", "J3e", "$$t", "oX", "s4e", "_1n", "Gqt", "dDe", "qGt", "GGt", "__n", "tmn", "Phe",
		"rge", "Ngn", "Rpe", "J7t", "vLt", "LLt", "WLt", "p9t", "Y9t", "y1n", "t4e", "n4e", "iX",
		"U$t", "H$t", "W$t", "K$t", "q$t", "G$t", "Y$t", "qqt", "aw", "P1n", "VPe", "eU", "tU", "o7",
		"YGt", "GX", "VDe", "tLe", "itn", "atn", "ltn", "Stn", "Etn", "inn", "HU", "T6e", "$on", "kfn", "Efn",
		"rhn", "ihn", "pH", "w_n", "S_n", "A_n", "lM"},
}

// "content" also holds chat and file data. Only inspect the props of
// the known tooltip components, never arbitrary objects with that key.
var tooltipComponents = map[string][]string{
	"index-hy9frvzd":      {"Yr", "E3e"},
	"CapabilitiesPage":    {"Ve"},
	"ControlPanelModal":   {"Et"},
	"ProjectControlPlane": {"ia"},
}

func (c captions) Exit(js.INode) {}
func (c captions) Enter(node js.INode) js.IVisitor {
	switch p := node.(type) {
	case *js.CallExpr:
		if len(c.tooltips) == 0 || len(p.Args.List) < 2 {
			break
		}
		fn, ok := p.X.(*js.DotExpr)
		if !ok {
			break
		}
		method, ok := fn.Y.(js.LiteralExpr)
		component, named := p.Args.List[0].Value.(*js.Var)
		props, object := p.Args.List[1].Value.(*js.ObjectExpr)
		if !ok || !named || !object || (string(method.Data) != "jsx" && string(method.Data) != "jsxs") || !slices.Contains(c.tooltips, string(component.Data)) {
			break
		}
		for _, prop := range props.List {
			if prop.Name != nil && prop.Name.IsIdent([]byte("content")) {
				c.mark(prop.Value)
			}
		}
	case *js.BindingObjectItem:
		if p.Key != nil {
			switch string(p.Key.Literal.Data) {
			case "confirmLabel", "cancelLabel", "confirmText", "cancelText", "allowLabel", "continueLabel", "skipLabel", "hint", "label", "loading", "noData":
				c.mark(p.Value.Default)
			}
		}
	case *js.VarDecl:
		if p.TokenType != js.ConstToken || p.Scope == nil || p.Scope.Parent != nil || len(c.constants) == 0 {
			break
		}
		for _, item := range p.List {
			name, ok := item.Binding.(*js.Var)
			literal, static := item.Default.(*js.LiteralExpr)
			if ok && static && slices.Contains(c.constants, string(name.Data)) {
				c.mark(literal)
			}
		}
	case *js.Property:
		if p.Name == nil {
			break
		}
		switch strings.Trim(string(p.Name.Literal.Data), `"'`) {
		case "scope":
			// A permission dialog also uses "scope" for a sentence describing
			// its effects. Never localize the scope IDs used for decisions.
			if lit, ok := p.Value.(*js.LiteralExpr); ok && bytes.ContainsRune(lit.Data, ' ') {
				c.mark(lit)
			}
		case "label", "title", "reason", "children", "description", "tooltip", "aria-label", "alt", "placeholder",
			"aria-description", "emptyText", "emptyTitle", "emptyDescription", "confirmLabel", "cancelLabel",
			"submitLabel", "message", "subtitle", "disabledReason", "helperText", "heading", "hint", "errorMessage",
			"buttonLabel", "actionLabel", "searchPlaceholder", "loadingLabel", "text", "caption", "body",
			"defaultTag", "desc", "helper", "benefit", "rowBenefit", "offHint", "toolsMissing", "clearLabel",
			"sub", "short", "inputAriaLabel", "sublabel", "allowLabel", "kindLabel", "tooltipContent", "badge", "defaultMessage",
			"headline", "emptyMessage", "ariaLabel", "help", "subHint", "warning", "inheritHint", "consentVerb",
			"menuLabel", "confirmText", "cancelText", "continueLabel", "skipLabel", "copyLabel", "maximizeLabel",
			"verb", "verbShort", "noun", "what", "working", "waitingTitle", "readingFiles", "readingAbout", "thinking", "writing", "cta":
			c.mark(p.Value)
		}
	}
	return c
}

func (c captions) mark(value js.IExpr) {
	switch v := value.(type) {
	case *js.LiteralExpr:
		if v.TokenType != js.StringToken || len(v.Data) < 3 {
			return
		}
		key := string(v.Data[1 : len(v.Data)-1])
		if bytes.ContainsRune(v.Data, '\\') && json.Unmarshal(v.Data, &key) != nil {
			return
		}
		if catalogs["zh-Hans"][key] != "" || catalogs["en"][key] != "" {
			c.marks[&v.Data[0]] = len(v.Data)
		}
	case *js.TemplateExpr:
		// Match only catalogued templates at known presentation sites.
		// The tag receives the untouched expressions, including nested ones.
		if v.Tag != nil || len(v.List) == 0 {
			return
		}
		var key strings.Builder
		for i, part := range v.List {
			key.Write(part.Value[1 : len(part.Value)-2])
			key.WriteString("{" + strconv.Itoa(i) + "}")
		}
		key.Write(v.Tail[1 : len(v.Tail)-1])
		if catalogs["zh-Hans"][key.String()] != "" || catalogs["en"][key.String()] != "" {
			c.marks[&v.List[0].Value[0]] = templateCaption
		}
	case *js.CondExpr:
		c.mark(v.X)
		c.mark(v.Y)
	case *js.ArrayExpr:
		for _, e := range v.List {
			if !e.Spread {
				c.mark(e.Value)
			}
		}
	case *js.BinaryExpr:
		if v.Op == js.AndToken || v.Op == js.OrToken || v.Op == js.NullishToken {
			c.mark(v.Y)
		}
	}
}

func translateScript(name string, data []byte) ([]byte, error) {
	input := parse.NewInputBytes(data)
	defer input.Restore()
	tree, err := js.Parse(input, js.Options{})
	if err != nil {
		return nil, err
	}
	marks := make(map[*byte]int)
	js.Walk(captions{marks: marks, constants: captionConstants[name], tooltips: tooltipComponents[name]}, tree)
	if len(marks) == 0 {
		return data, nil
	}
	src := input.Bytes()
	var out bytes.Buffer
	out.Grow(len(src) + len(marks)*16)
	start := 0
	for i := range src {
		if src[i] == '`' && marks[&src[i]] == templateCaption {
			out.Write(src[start:i])
			out.WriteString("globalThis.dcsTemplate")
			start = i
			continue
		}
		if src[i] != '"' && src[i] != '\'' {
			continue
		}
		if size := marks[&src[i]]; size > 0 {
			out.Write(src[start:i])
			out.WriteString("globalThis.dcsT(")
			out.Write(src[i : i+size])
			out.WriteByte(')')
			start = i + size
		}
	}
	out.Write(src[start:])
	return out.Bytes(), nil
}

func translateComponents(web map[string][]byte) error {
	for name, data := range web {
		if path.Dir(name) != "assets" || !strings.HasSuffix(name, ".js") {
			continue
		}
		base, _, _ := strings.Cut(path.Base(name), "-")
		// The index chunks include third-party libraries. Only process
		// explicitly identified application modules.
		if base == "index" {
			base = strings.TrimSuffix(path.Base(name), ".js")
		}
		if !uiModules[base] {
			continue
		}
		out, err := translateScript(base, data)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if len(out) != len(data) {
			web[name] = out
			delete(web, name+".br")
			delete(web, name+".gz")
		}
	}
	return nil
}

var uiModules = map[string]bool{
	"index-hy9frvzd": true, "index-ku9gm67q": true, "index-m8qc2zd0": true,
	"ArtifactTile": true, "AudioPreview": true, "CapabilitiesPage": true, "CloudStorageModal": true,
	"CodePane": true, "ComputePane": true, "ControlPanelModal": true, "CsvPreview": true,
	"DocxPreview": true, "EditableLatexPreview": true, "EditableMarkdownPreview": true, "EditableTextPreview": true,
	"EnvironmentSnapshotDrawer": true, "ExportToCloudModal": true, "FileBrowserPane": true, "FilesOverlay": true,
	"GenomePreview": true, "HScrollHint": true, "HostMcpAppTile": true, "HtmlAnnotationOverlay": true,
	"HtmlPreview": true, "ImagePreview": true, "KernelNotebookPane": true, "LineageMessagesDrawer": true,
	"MSAPreview": true, "McpAppTile": true, "MemoryScreen": true, "MoleculePreview": true,
	"NoteModal": true, "NotePreviewModal": true, "NotebookPreview": true, "OnboardingElicitCard": true,
	"OnboardingFlow": true, "OrgNetworkAllowlistBanner": true, "ParquetPreview": true, "PdfPreview": true, "PermissionsWidgetCard": true,
	"PlanPreview": true, "ProjectControlPlane": true, "ProjectDashboard": true, "ProjectSection": true,
	"ProjectSettings": true, "ProvenancePane": true, "RemoteTextPreview": true, "RightPaneTabContent": true,
	"SessionNotebookModal": true, "SpreadsheetPreview": true, "StructurePreview": true, "TextPreview": true,
	"OnboardingDropZone": true, "MarkdownDiffView": true, "latexRenderBudget": true, "VideoPreview": true, "common": true, "primitives": true,
}
