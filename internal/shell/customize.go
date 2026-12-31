// Package shell adapts the pinned workspace before it is relabeled and signed.
package shell

import (
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"strconv"
	"strings"
)

const Version = "0.1.3"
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
		"__PRODUCT__", Product, "__VERSION__", Version, "__STEP__", html.EscapeString(step),
	).Replace(startup)
}

func (l Language) StartupHTML() string {
	return `<!doctype html><html lang="` + l.Code() + `"><meta charset="utf-8"><title>` + Title +
		`</title><body>` + startupView(l.Text("Initializing workspace…")) + "</body></html>"
}

func desktopScript(l Language) []byte {
	view := startupView(l.Text("Connecting to workspace…"))
	labels := map[string]map[string]string{}
	for code := range catalogs {
		lang := Language{Preference: code}
		labels[code] = map[string]string{
			"unconfigured": lang.Text("Configure a model in Settings"),
			"choose":       lang.Text("Choose a model in Settings → Model."),
			"low":          lang.Text("low"), "medium": lang.Text("medium"), "high": lang.Text("high"), "max": lang.Text("max"),
		}
	}
	data, _ := json.Marshal(labels)
	return []byte(adapter + "\n" + routes + "\nmodule.exports.labels = " + string(data) + ";\nmodule.exports.useLanguage({preference:" + strconv.Quote(l.Code()) + "});\nmodule.exports.startup = " + strconv.Quote(view) + ";\n")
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

func customize(web map[string][]byte, l Language) error {
	tables, err := json.Marshal(catalogs)
	if err != nil {
		return err
	}
	initial, err := json.Marshal(l)
	if err != nil {
		return err
	}
	web["assets/dcs-language.js"] = []byte(strings.NewReplacer("__CATALOGS__", string(tables), "__LANGUAGE__", string(initial)).Replace(bootstrap))
	web["icon-192.png"], web["icon-512.png"], web["icon-maskable-512.png"] = icon192, icon512, maskable512
	// Use the original URLs inside a new, ephemeral browser session.
	web["favicon.svg"] = []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 192 192" width="192" height="192"><image width="192" height="192" href="data:image/png;base64,` + base64.StdEncoding.EncodeToString(icon192) + `"/></svg>`)
	for _, name := range []string{"favicon.svg", "icon-192.png", "icon-512.png", "icon-maskable-512.png"} {
		delete(web, name+".br")
		delete(web, name+".gz")
	}
	for _, name := range []string{"index.html", "manifest.webmanifest", "assets/index-hy9frvzd.js", "assets/ProjectDashboard-o597fyhb.js", "assets/ProjectSettings-kkg1tokm.js", "assets/ControlPanelModal-eydnf6zm.js", "assets/CapabilitiesPage-ihqyxm3v.js", "assets/common-f16kb3qq.js", "assets/ProjectControlPlane-ir46tbih.js", "assets/RightPaneTabContent-j88a22uz.js"} {
		s := script{name: name, text: string(web[name])}
		switch name {
		case "index.html":
			s.replace(`lang="en"`, `lang="`+l.Code()+`"`)
			s.replace(`src="./assets/index-hy9frvzd.js"`, `src="./assets/dcs-language.js"`)
			s.replace(`<div id="root"></div>`, startupView(l.Text("Loading projects…"))+`<div id="root"></div>`)
			s.replace("<title>Claude Science</title>", "<title>"+Title+"</title>")
		case "manifest.webmanifest":
			s.replace(`"Claude Science"`, `"`+Title+`"`)
			s.replace(`"Claude"`, `"DeClaude"`)
		case "assets/index-hy9frvzd.js":
			mainScript(&s)
		case "assets/ProjectControlPlane-ir46tbih.js":
			s.labels("Today", "Yesterday", "This week", "Older")
			s.replace(`key:"active",label:"Active"`, `key:"active",label:dcsT("Active sessions")`)
		case "assets/RightPaneTabContent-j88a22uz.js":
			s.labels("Newest first", "Recently viewed", "Name A–Z")
			s.replace("`Sort artifacts: ${qe(s)}`", `dcsT("Sort artifacts: {order}",{order:qe(s)})`)
		case "assets/common-f16kb3qq.js":
			s.replace("label:`${r} (${a})`", "label:`${dcsT(r)} (${a})`")
		case "assets/CapabilitiesPage-ihqyxm3v.js":
			s.labels("Shared /tmp", "SSH hosts", "Cloud providers", "Model endpoints",
				"Servers, clusters or job submission nodes from your SSH host lists",
				"Scientific models Claude can reach at a local or remote URL",
				"Serverless GPUs on your own Modal account — connect in about a minute.")
			s.replace("sub:Wd,children:Gd", "sub:dcsT(Wd),children:Gd")
			s.replace("sub:`Where ${J} keeps your projects, files, and history on this machine`", `sub:dcsT("Where {app} keeps your projects, files, and history on this machine",{app:J})`)
		case "assets/ProjectDashboard-o597fyhb.js":
			s.replace("`Open project ${_}`", `dcsT("Open project {name}",{name:_})`)
			dashboardSettings(&s)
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
	return translateComponents(web)
}

func mainScript(s *script) {
	s.labels("Edit message", "Not available on example sessions — read-only", "Viewer closed")
	s.replace(`function Ike(e){`, `function Ike(e){if(document.documentElement.lang==="zh-Hans")return Lke(e);`)
	s.replace(`function tqe(e,t,n,r,s){`, `function tqe(e,t,n,r,s){n=document.documentElement.lang;`)
	s.replace("q.setAttribute(\"aria-label\",`Model: ${M}`)", `q.setAttribute("aria-label",dcsT("Model: {name}",{name:M}))`)
	s.replace("\"aria-label\":`Model: ${M}`", `"aria-label":dcsT("Model: {name}",{name:M})`)
	s.replace(`case"files":return"Files";case"file":`, `case"files":return dcsT("Files");case"file":`)
	s.replace(`case"files":return"Files";case"notebook":`, `case"files":return dcsT("Files");case"notebook":`)
	s.replace(`return rt(e.title)||"Notebook";case"compute":return"Compute";default:return"Tab"`, `return rt(e.title)||dcsT("Notebook");case"compute":return dcsT("Compute");default:return dcsT("Tab")`)
	s.replace(`return t?rt(t):"Notebook"}case"compute":return"Compute monitor";default:return"Viewer"`, `return t?rt(t):dcsT("Notebook")}case"compute":return dcsT("Compute monitor");default:return dcsT("Viewer")`)
	s.replace(`return V3(e)?"Close notebook":e.kind==="files"?"Close Files":"Close tab"`, `return dcsT(V3(e)?"Close notebook":e.kind==="files"?"Close Files":"Close tab")`)
	s.replace("`Viewing ${age(d)}`", `dcsT("Viewing {name}",{name:age(d)})`)

	s.replace(`function lze(e,t){return t?`, `function lze(e,t){e=dcsT(e);return t?`)
	s.cut("function Vtn(e,t=u2){", "function sZ({open:e,title:t,message:n,")
	s.replace("function sZ({open:e,title:t,message:n,", `function Vtn(search,mac=u2){
   return search ? dcsT("Ask anything — @ for artifacts, # for sessions, / for skills, {shortcut} to search...",{shortcut:mac?"⌘K":"Ctrl+K"})
     : dcsT("Ask anything — @ for artifacts, # for sessions, / for skills...")
 }
 function sZ({open:e,title:t,message:n,`)
	s.replace("label:`${p&&IY(E)||Hh(E)} (unavailable)`", `label:dcsT("{model} (unavailable)",{model:p&&IY(E)||Hh(E)})`)
	s.replace("function Pke(e){", "function dcsRawAge(e){")
	s.cut("function tvn(e,t){const n=Pke(e);", "const lct=!0,cct=")
	s.replace("const lct=!0,cct=", `function Pke(e){
   const age=dcsRawAge(e);
   if (!Dke.test(age)) return dcsT(age);
   const [,n,unit]=age.match(/^(\d+)(.+)$/);
   return dcsT("{n}"+unit,{n});
 }
 function tvn(e,waiting){
   const age=dcsRawAge(e);
   if (!age) return "";
   if (age==="now") return dcsT(waiting?"just asked":"active now");
   const key=Dke.test(age)?(waiting?"waiting {time}":"active {time} ago"):(waiting?"waiting since {time}":"last active {time}");
   return dcsT(key,{time:Pke(e)});
 }
 function Lke(e) {
   const age=dcsRawAge(e);
   return age==="now"?dcsT("just now"):Dke.test(age)?dcsT("{time} ago",{time:Pke(e)}):age;
 }
 const lct=!0,cct=`)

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
}

func dashboardSettings(s *script) {
	// Readiness belongs to the dashboard, independent of the model selector
	// and background discovery. Also expose the dashboard's own error UI.
	const dashboard = `const{dashboard:e,isLoading:a,error:s,refetch:c}=Js(),n=oe()`
	s.replace(dashboard, `const{dashboard:e,isLoading:a,error:s,refetch:c}=Js();
l.useLayoutEffect(()=>{
  if (!a || s) window.dcsLaunch?.close();
}, [a,s]);
const n=oe()`)
}

// Standalone label constants outside JSX. Each literal occurs exactly once
// in the named pinned chunk. IDs and data values are never dictionary keys.
func (s *script) labels(keys ...string) {
	for _, key := range keys {
		quoted := strconv.Quote(key)
		s.replace(quoted, "dcsT("+quoted+")")
	}
}

func settings(s *script) {
	s.labels("Pinned sessions are visible across projects", "Not set", "Removed", "Shared", "Shared (re-ask pending)", "Declined",
		"Connected directly", "Not configured — packages come from the public hosts (conda.anaconda.org, pypi.org)")
	s.replace("heading:`${De} domains`,sub:Mt", `heading:dcsT("{app} domains",{app:De}),sub:dcsT(Mt)`)
	s.replace("children:[m.label,e.jsx(", "children:[dcsT(m.label),e.jsx(")
	s.replace("description:`Used for background review when work completes.", "description:`${dcsT('Used for background review when work completes.')}")

	// Keep the original Model section, selectors, callbacks and organization
	// locks. Use a settings tab like Network, without routing to a plugin.
	s.replace(`label:"Commercial use (default)"`, `label:"Commercial use"`)
	s.replace(`label:"Non-commercial use"`, `label:"Non-commercial use (default)"`)
	anchor := `["skills","connectors","agents","memory","compute"].map(p=>ms(p))`
	s.replace(anchor, `e.jsx("li",{children:e.jsx(Le,{active:E==="model",icon:"Shapes",onClick:()=>de("model"),"data-testid":"settings-tab-model",children:"Model"})}),`+anchor)
	block := s.cut(`e.jsxs(me,{title:"Model",children:[e.jsx(oi,{}),`, `e.jsxs(me,{title:"Notifications",`)
	s.replace(`e.jsx("div",{className:E==="general"?"":"hidden",children:An})`,
		`E==="model"&&e.jsxs("div",{className:"p-4","data-testid":"settings-panel-model",children:[e.jsx(DCSModels,{refresh:m,preferred:k?.state?.model}),`+block+`]}),e.jsx("div",{className:E==="general"?"":"hidden",children:An})`)
	s.replace(`Bt&&(Ke||Se||zt&&ut)`, `!D?.api_mode&&Bt&&(Ke||Se||zt&&ut)`)
	s.replace(`label:"Default model",description:ot?`, `label:"Default model",description:ot&&!D?.api_mode?`)
	licensing := s.cut(`ne&&(re!==null||Y)&&e.jsx(me,{title:"Licensing",`, `e.jsxs(me,{title:"Appearance",`)
	s.replace(`e.jsxs(me,{title:"Appearance",`, `e.jsx(DCSLanguage,{}),e.jsxs(me,{title:"Appearance",`)
	s.replace(`e.jsx(Ci,{}),e.jsx(Ei,{}),`, `e.jsx(Ci,{}),`+licensing+`e.jsx(Ei,{}),`)
	// Focus the selected tab without depending on a translated accessible name.
	s.replace(`nav[aria-label="Settings"] [data-testid=`, `nav [data-testid=`)
	s.replace(`{general:"General",usage:"Usage",network:"Network"}`, `{model:dcsT("Model"),general:dcsT("General"),usage:dcsT("Usage"),network:dcsT("Network")}`)
	s.replace(`system:"System"}`, `system:dcsT("System")}`)
	s.replace(`{auto:"System",light:"Light",dark:"Dark"}`, `{auto:dcsT("System"),light:dcsT("Light"),dark:dcsT("Dark")}`)
	s.cut("function Ci({stateOverride:t})", "const _i=o.lazy(")
	s.text += "\n" + strings.ReplaceAll(panel, "__VERSION__", Version)
}
