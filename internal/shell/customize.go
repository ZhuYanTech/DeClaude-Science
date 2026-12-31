// Package shell adapts the pinned workspace before it is relabeled and signed.
package shell

import (
	_ "embed"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
)

const Version = "0.1.2"
const Product = "DeClaude Science"
const Title = Product + " v" + Version

//go:embed routes.cjs
var routes string

//go:embed adapter.cjs
var adapter string

//go:embed startup.html
var startup string

// The first window and the handoff page cannot request workspace assets.
// Keep the same branded card on screen through all three documents.
func startupView(step string) string {
	return strings.NewReplacer(
		"__ICON__", "data:image/png;base64,"+base64.StdEncoding.EncodeToString(icon192),
		"__PRODUCT__", Product, "__VERSION__", Version, "__STEP__", step,
	).Replace(startup)
}

func StartupHTML() string {
	return `<!doctype html><html lang="en"><meta charset="utf-8"><title>` + Title +
		`</title><body>` + startupView("Initializing workspace…") + "</body></html>"
}

func desktopScript() []byte {
	view := startupView("Connecting to workspace…")
	return []byte(adapter + "\n" + routes + "\nmodule.exports.startup = " + strconv.Quote(view) + ";\n")
}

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

func customize(web map[string][]byte) error {
	web["icon-192.png"], web["icon-512.png"], web["icon-maskable-512.png"] = icon192, icon512, maskable512
	// Use the original URLs inside a new, ephemeral browser session.
	web["favicon.svg"] = []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 192 192" width="192" height="192"><image width="192" height="192" href="data:image/png;base64,` + base64.StdEncoding.EncodeToString(icon192) + `"/></svg>`)
	for _, name := range []string{"favicon.svg", "icon-192.png", "icon-512.png", "icon-maskable-512.png"} {
		delete(web, name+".br")
		delete(web, name+".gz")
	}
	for _, name := range []string{"index.html", "manifest.webmanifest", "assets/index-hy9frvzd.js", "assets/ProjectDashboard-o597fyhb.js", "assets/ProjectSettings-kkg1tokm.js", "assets/ControlPanelModal-eydnf6zm.js"} {
		s := script{name: name, text: string(web[name])}
		switch name {
		case "index.html":
			s.replace(`<div id="root"></div>`, startupView("Loading projects…")+`<div id="root"></div>`)
			s.replace("<title>Claude Science</title>", "<title>"+Title+"</title>")
		case "manifest.webmanifest":
			s.replace(`"Claude Science"`, `"`+Title+`"`)
			s.replace(`"Claude"`, `"DeClaude"`)
		case "assets/index-hy9frvzd.js":
			s.replace(`if(vut(),(t==null?void 0:t.authenticated)===!1)`, `if(vut(),t?.authenticated===false&&!t.api_mode)`)
			s.replace(`function yat(e){var t;if(e.settled)return`, `function yat(e){var t;if(e.settled)return !!e.auth?.api_mode||`)
			s.replace(`defaultModelId:u}=e,d=Vw();f.useEffect(()=>{const h=xIe(`, `defaultModelId:u}=e,d=Vw(),privateWorkspace=Wi()?.api_mode;f.useEffect(()=>{if(privateWorkspace)return;const h=xIe(`)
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
		case "assets/ProjectDashboard-o597fyhb.js":
			// Readiness belongs to the dashboard, independent of the model selector
			// and background discovery. Also expose the dashboard's own error UI.
			const dashboard = `const{dashboard:e,isLoading:a,error:s,refetch:c}=Js(),n=oe()`
			s.replace(dashboard, `const{dashboard:e,isLoading:a,error:s,refetch:c}=Js();
l.useLayoutEffect(()=>{
  if (!a || s) window.dcsLaunch?.close();
}, [a,s]);
const n=oe()`)
		case "assets/ProjectSettings-kkg1tokm.js":
			s.replace("if(!a)return v;const m=()=>_e();", "if(a?.api_mode||!a)return v;const m=()=>_e();")
		case "assets/ControlPanelModal-eydnf6zm.js":
			settings(&s)
		}
		if s.err != nil {
			return s.err
		}
		web[name] = []byte(s.text)
		delete(web, name+".br")
		delete(web, name+".gz")
	}
	return nil
}

func settings(s *script) {
	// Keep the original Model section, selectors, callbacks and organization
	// locks. Use a settings tab like Network, without routing to a plugin.
	s.replace(`const Pt={general:"General",`, `const Pt={model:"Model",general:"General",`)
	s.replace(`label:"Commercial use (default)"`, `label:"Commercial use"`)
	s.replace(`label:"Non-commercial use"`, `label:"Non-commercial use (default)"`)
	anchor := `["skills","connectors","agents","memory","compute"].map(p=>ms(p))`
	s.replace(anchor, `e.jsx("li",{children:e.jsx(Le,{active:E==="model",icon:"Shapes",onClick:()=>de("model"),"data-testid":"settings-tab-model",children:"Model"})}),`+anchor)
	block := s.cut(`e.jsxs(me,{title:"Model",children:[e.jsx(oi,{}),`, `e.jsxs(me,{title:"Notifications",`)
	s.replace(`e.jsx("div",{className:E==="general"?"":"hidden",children:An})`,
		`E==="model"&&e.jsxs("div",{className:"p-4","data-testid":"settings-panel-model",children:[e.jsx(DCSModels,{refresh:m,preferred:k?.state?.model}),`+block+`]}),e.jsx("div",{className:E==="general"?"":"hidden",children:An})`)
	s.replace(`Bt&&(Ke||Se||zt&&ut)`, `!D?.api_mode&&Bt&&(Ke||Se||zt&&ut)`)
	s.replace(`label:"Default model",description:ot?`, `label:"Default model",description:ot&&!D?.api_mode?`)
	s.cut("function Ci({stateOverride:t})", "const _i=o.lazy(")
	s.text += "\n" + strings.ReplaceAll(panel, "__VERSION__", Version)
}
