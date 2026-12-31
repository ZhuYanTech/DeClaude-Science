// Package shell adapts the pinned workspace before it is relabeled and signed.
package shell

import (
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/ZhuYanTech/CS-Manager/internal/workspaceassets"
	"github.com/ZhuYanTech/CS-Manager/resources/workspace"
)

const Version = "0.1.0"
const Product = "DeClaude Science"
const Title = Product + " v" + Version

//go:embed routes.cjs
var routes string

//go:embed adapter.cjs
var adapter string

//go:embed panel.js
var panel string

// These sizes and the macOS iconset share the master in assets/DeClaude.icon/Assets/DeClaude.png.
//
//go:embed icons/icon-192.png
var icon192 []byte

//go:embed icons/icon-512.png
var icon512 []byte

//go:embed icons/icon-maskable-512.png
var maskable512 []byte

//go:embed customize.go
var patchSource string

// All edits target a single occurrence. Reject unknown distributions instead
// of partially applying a UI or sending traffic through a mismatched adapter.
type script struct {
	name, text string
	err        error
}

func (s *script) replace(from, to string) {
	if s.err != nil {
		return
	}
	if strings.Count(s.text, from) != 1 {
		s.err = fmt.Errorf("%s: expected one %q", s.name, from)
		return
	}
	s.text = strings.Replace(s.text, from, to, 1)
}

func (s *script) cut(start, end string) string {
	if s.err != nil {
		return ""
	}
	i, j := strings.Index(s.text, start), strings.Index(s.text, end)
	if i < 0 || j <= i || strings.Count(s.text, start) != 1 || strings.Count(s.text, end) != 1 {
		s.err = fmt.Errorf("%s: ambiguous section %q … %q", s.name, start, end)
		return ""
	}
	part := s.text[i:j]
	s.text = s.text[:i] + s.text[j:]
	return part
}

func runtimeAdapter(raw string) (string, error) {
	s := script{name: "local-runtime.cjs", text: raw}
	s.cut("function selectedModel(state)", "function defaultModel(settings)")
	s.replace("function defaultModel(settings)", "function selectedModel() { return profiles()[0]?.id || DEFAULT_MODEL; }\nfunction defaultModel(settings)")
	// Match the detected subscription's default in Science's selector when
	// the user hasn't chosen a workspace-wide effort.
	s.replace("return readState(settings).effort ?? undefined;", "return selectedEffort(readState(settings));")
	s.replace("const model = selectedModel(state);", "const model = selectedModel(state); state.effort = selectedEffort(state);")
	s.replace("const model = selectedModel(next);", "const model = selectedModel(next); next.effort = selectedEffort(next);")
	s.replace("body.model = model;", `const route = profiles().find(p => p.id === model);
      if (!route) throw Error('Choose a model in Settings → Model.');
      body.model = route.model;`)
	s.replace("headers.delete('content-length');", "headers.delete('content-length'); headers.set('x-declaude-route', route.id);")
	s.replace("headers: {'Content-Type': 'application/json', ...", "headers: {'Content-Type': 'application/json', 'x-declaude-route': req.headers.get('x-declaude-route') || '', ...")
	s.replace("const rows = body.data;", "const rows = body.data.length > 1 ? body.data.filter(row => row.id !== DEFAULT_MODEL) : body.data;")
	s.replace("next.model = input.model || DEFAULT_MODEL;", `if (input.model && input.model !== DEFAULT_MODEL) {
      const saved = await manage({action: 'prefer', profile: {id: input.model}});
      if (!saved.ok) throw invalid('Could not save preferred model');
    }
    next.model = selectedModel();`)
	return s.text + "\n" + adapter, s.err
}

// Install is called once before the first workspace build. Changing any
// embedded resource invalidates the cached private bundle on the next run.
func Install() (string, error) {
	code, err := runtimeAdapter(string(workspace.Adapter))
	if err != nil {
		return "", err
	}
	workspace.Adapter = []byte(code)
	workspace.Bootstrap = append(workspace.Bootstrap, []byte("\n"+routes)...)
	workspaceassets.Customize = customize
	digest := sha256.New()
	for _, asset := range [][]byte{[]byte(patchSource), []byte(panel), workspace.Adapter, workspace.Bootstrap, icon192, icon512, maskable512} {
		digest.Write(asset)
	}
	return fmt.Sprintf("%x", digest.Sum(nil)), nil
}

func customize(web map[string][]byte) error {
	web["icon-192.png"], web["icon-512.png"], web["icon-maskable-512.png"] = icon192, icon512, maskable512
	// Keep the original favicon URL for the shell. relabel only drops
	// precompressed JS/HTML/etc., so explicitly discard stale image copies.
	web["favicon.svg"] = []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 192 192" width="192" height="192"><image width="192" height="192" href="data:image/png;base64,` + base64.StdEncoding.EncodeToString(icon192) + `"/></svg>`)
	for _, name := range []string{"favicon.svg", "icon-192.png", "icon-512.png", "icon-maskable-512.png"} {
		delete(web, name+".br")
		delete(web, name+".gz")
	}
	for _, name := range []string{"index.html", "manifest.webmanifest", "assets/index-hy9frvzd.js", "assets/ProjectSettings-kkg1tokm.js", "assets/ControlPanelModal-eydnf6zm.js"} {
		s := script{name: name, text: string(web[name])}
		switch name {
		case "index.html":
			s.replace("<title>Claude Science</title>", "<title>"+Title+"</title>")
		case "manifest.webmanifest":
			s.replace(`"Claude Science"`, `"`+Title+`"`)
			s.replace(`"Claude"`, `"DeClaude"`)
		case "assets/index-hy9frvzd.js":
			s.replace(`const an="Claude Science",`, `const an="`+Product+`",`)
			s.replace(`GSe="Beta"`, `GSe="v`+Version+`"`)
			s.replace(`aat="./favicon.svg"`, `aat="./icon-192.png"`)
			// Keep the original wordmark, responsive visibility and heading.
			// The compact dashboard omits the second (version) line.
			const wordmark = `{size:e=28,note:t=GSe,className:n,align:r="start",as:s="span"}`
			s.replace("function Uyn("+wordmark+"){", `function Uyn({size=28,note=GSe,className,...props}){
  const side = Math.round(size * (note ? 1.54 : 1.375));
  return a.jsxs("div",{className:(className || "flex")+" items-center",style:{gap:Math.round(size*.42)},
    "data-testid":"declaude-brand",children:[
      a.jsx(lat,{size:side,className:"shrink-0"}),
      a.jsx(DCSWordmark,{...props,size,note})
    ]})
}
function DCSWordmark(`+wordmark+`){`)
			// At narrow widths let the title wrap at its space before
			// squeezing any of the fixed-size dashboard controls offscreen.
			s.replace(`style:{...cat,fontSize:e,lineHeight:1,letterSpacing:"-0.015em"},children:an`,
				`style:{...cat,fontSize:t?e:"clamp(14px,4.1vw,16px)",whiteSpace:t?"nowrap":"normal",lineHeight:1,letterSpacing:"-0.015em"},children:an`)
			s.replace("const c=e?`Claude ${e}`:\"Claude\",u=n?", "const c=e===\""+Product+"\"?e:e?`Claude ${e}`:\"Claude\",u=n?")
		case "assets/ProjectSettings-kkg1tokm.js":
			s.cut("if(!a)return v;if(a.api_mode)return n.jsxs(B.Root,", "const m=()=>_e();")
			s.replace("const m=()=>_e();", "if(!a||a.api_mode)return v;const m=()=>_e();")
		case "assets/ControlPanelModal-eydnf6zm.js":
			settings(&s)
		}
		if s.err != nil {
			return s.err
		}
		web[name] = []byte(s.text)
	}
	return nil
}

func settings(s *script) {
	// Keep the original Model section, selectors, callbacks and organization
	// locks. Use a settings tab like Network, without routing to a plugin.
	s.replace(`const Pt={general:"General",`, `const Pt={model:"Model",general:"General",`)
	anchor := `We&&e.jsx("li",{children:e.jsx(Le,{active:E==="network"`
	s.replace(anchor, `e.jsx("li",{children:e.jsx(Le,{active:E==="model",icon:"Shapes",onClick:()=>de("model"),"data-testid":"settings-tab-model",children:"Model"})}),`+anchor)
	block := s.cut(`e.jsxs(me,{title:"Model",children:[e.jsx(oi,{}),`, `e.jsxs(me,{title:"Notifications",`)
	s.replace(`e.jsx("div",{className:E==="general"?"":"hidden",children:An})`,
		`E==="model"&&e.jsxs("div",{className:"p-4","data-testid":"settings-panel-model",children:[e.jsx(DCSModels,{refresh:m,preferred:k?.state?.model}),`+block+`]}),e.jsx("div",{className:E==="general"?"":"hidden",children:An})`)
	s.replace(`D?.api_mode?e.jsx(me,{title:"Local API",children:e.jsx(W,{label:"Model source",description:"Models are supplied by your local API."})}):Bt`, `!D?.api_mode&&Bt`)
	s.cut("function Ci({stateOverride:t})", "const _i=o.lazy(")
	s.text += "\n" + strings.ReplaceAll(panel, "__VERSION__", Version)
}
