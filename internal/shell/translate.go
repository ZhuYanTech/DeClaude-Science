package shell

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/js"
)

// Only wrap static strings in presentation properties and known UI constants.
// Never evaluate expressions or translate text read from a data object.
// The parser's literal slices point into its input. Indexing them by their
// first byte preserves every other byte (including comments and source maps).
type captions struct {
	marks     map[*byte]int
	constants []string
}

// The pinned UI also stores some descriptions in module constants outside
// JSX. Only these bindings can supply a caption, and only for cataloged text.
var captionConstants = map[string][]string{
	"CapabilitiesPage":          {"Ln", "ga"},
	"ControlPanelModal":         {"Ks"},
	"HtmlPreview":               {"qe"},
	"OnboardingFlow":            {"Fc", "nl"},
	"OrgNetworkAllowlistBanner": {"d"},
	"index-hy9frvzd":            {"h9t", "Z3e", "Q3e", "J3e", "$$t", "oX", "s4e", "_1n", "Gqt", "dDe", "qGt", "GGt", "__n", "tmn", "Phe"},
}

func (c captions) Exit(js.INode) {}
func (c captions) Enter(node js.INode) js.IVisitor {
	switch p := node.(type) {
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
		case "label", "title", "children", "description", "tooltip", "aria-label", "alt", "placeholder",
			"aria-description", "emptyText", "emptyTitle", "emptyDescription", "confirmLabel", "cancelLabel",
			"submitLabel", "message", "subtitle", "disabledReason", "helperText", "heading", "hint", "errorMessage",
			"buttonLabel", "actionLabel", "searchPlaceholder", "loadingLabel", "text", "caption", "body",
			"defaultTag", "desc", "helper", "benefit", "rowBenefit", "offHint", "toolsMissing", "clearLabel",
			"sub", "short", "inputAriaLabel", "sublabel", "allowLabel", "kindLabel", "tooltipContent", "badge", "defaultMessage":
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
	js.Walk(captions{marks: marks, constants: captionConstants[name]}, tree)
	if len(marks) == 0 {
		return data, nil
	}
	src := input.Bytes()
	var out bytes.Buffer
	out.Grow(len(src) + len(marks)*16)
	start := 0
	for i := range src {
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
	"VideoPreview": true, "common": true, "primitives": true,
}
