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

const Version = "0.1.5"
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
	for _, name := range []string{
		"index.html", "manifest.webmanifest",
		"assets/index-hy9frvzd.js", "assets/ProjectDashboard-o597fyhb.js",
		"assets/ProjectSettings-kkg1tokm.js", "assets/ControlPanelModal-eydnf6zm.js",
		"assets/CapabilitiesPage-ihqyxm3v.js", "assets/common-f16kb3qq.js",
		"assets/ProjectControlPlane-ir46tbih.js", "assets/ProjectSection-dmekek8l.js",
		"assets/RightPaneTabContent-j88a22uz.js", "assets/ArtifactTile-ie8jidy5.js",
		"assets/KernelNotebookPane-hbrza54t.js", "assets/useSessionActions-ejl2q151.js",
	} {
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
		case "assets/ProjectSection-dmekek8l.js":
			s.replace("R=`New to ${m}? These analyses show what Claude can do across the sciences. Open one to see how it works, then try your own.`",
				`R=dcsT("New to {app}? Explore these examples to see how to analyze data in different fields, then try your own.",{app:m})`)
		case "assets/KernelNotebookPane-hbrza54t.js":
			s.labels("Main agent")
		case "assets/ArtifactTile-ie8jidy5.js":
			s.repeatedLabel("Download failed — please try again.", 4)
			s.labels("Open as tab", "Failed to rename artifact", "Failed to save")
		case "assets/useSessionActions-ejl2q151.js":
			s.repeatedLabel("Another edit is still being applied — wait a moment and try again.", 2)
			s.repeatedLabel("Download failed — please try again.", 2)
			s.labels(
				"Couldn't resume this session.", "Couldn't submit the edit — the session couldn't be resolved. Reload the page and try again.",
				"Couldn't submit the new answer — the session couldn't be resolved. Reload the page and try again.",
				"Failed to change the answer — please try again.", "Failed to fork the conversation — please try again.",
				"The session is still busy — let it finish or stop it, then submit your edit again.", "This session is already resuming.")
		case "assets/ProjectControlPlane-ir46tbih.js":
			s.replace(`return nt(t)?"needs your input":t.status==="processing"?"working":""`, `return nt(t)?dcsT("needs your input"):t.status==="processing"?dcsT("working"):""`)
			s.labels("Search artifacts…", "Search sessions…", "Search this project…", "Artifacts scope", "Sessions scope", "Scope cleared", "Searching everywhere",
				"Untitled session", "Couldn't unarchive project", "Ran without asking you", "You allowed it", "You denied it",
				"Allowed by a saved permission", "No answer, so it didn't run", "Cancelled before it ran")

			s.replace("Claude's code may reach ${n?", "Code run by the agent may reach ${n?")
			s.replace("even ones you haven't shared with Claude:", "even ones you haven't shared with the agent:")
			s.replace("before Claude works. See Customize > Permissions.", "before starting work. See Customize > Permissions.")
			s.replace("to where Claude's code writes`", "to a location writable by the agent`")
			s.replace("to where Claude's code writes, or be a submodule's folder", "to a location writable by the agent, or be a submodule's folder")
			s.labels("Today", "Yesterday", "This week", "Older")
			s.replace(`key:"active",label:"Active"`, `key:"active",label:dcsT("Active sessions")`)
		case "assets/RightPaneTabContent-j88a22uz.js":
			s.labels("Newest first", "Recently viewed", "Name A–Z", "Source not available.", "Deleted session",
				"Couldn't update artifact priority — please try again.", "Your daemon doesn't support directory listing yet — update it to browse files.")
			for _, key := range []string{"Pinned", "Your uploads", "Unfiled"} {
				s.replace("return"+strconv.Quote(key), "return dcsT("+strconv.Quote(key)+")")
			}
			s.replace("`Sort artifacts: ${qe(s)}`", `dcsT("Sort artifacts: {order}",{order:qe(s)})`)
		case "assets/common-f16kb3qq.js":
			s.replace("label:`${r} (${a})`", "label:`${dcsT(r)} (${a})`")
		case "assets/CapabilitiesPage-ihqyxm3v.js":
			s.replace("`${g?\"Detach from\":\"Attach to\"} ${D}`", `dcsT(g?"Detach from {0}":"Attach to {0}",[D])`)
			s.replace("`${D?\"Disable\":\"Enable\"} ${r.displayName??r.name}`", `dcsT(D?"Disable {0}":"Enable {0}",[r.displayName??r.name])`)
			s.replace("`${s?\"Disable\":\"Enable\"} ${o}`", `dcsT(s?"Disable {0}":"Enable {0}",[o])`)
			s.countCaption("`Attached to ${s} agent${s===1?\"\":\"s\"}`", "Attached to {n} agents", "s")
			s.countCaption("`Remove ${u} skill${u===1?\"\":\"s\"}`", "Remove {n} skills", "u")
			s.countCaption("`Import ${a.size} skill${a.size===1?\"\":\"s\"}`", "Import {n} skills", "a.size")
			s.countCaption("`Update ${a.size} skill${a.size===1?\"\":\"s\"}`", "Update {n} skills", "a.size")
			s.labels("Shared /tmp", "SSH hosts", "Cloud providers", "Model endpoints",
				"Servers, clusters or job submission nodes from your SSH host lists",
				"Scientific models Claude can reach at a local or remote URL",
				"Serverless GPUs on your own Modal account — connect in about a minute.")
			s.labels("None were found that lead to where Claude's code writes.")
			s.replace("before Claude works.`", "before starting work.`")
			s.replace("sub:Wd,children:Gd", "sub:dcsT(Wd),children:Gd")
			s.replace("sub:`Where ${J} keeps your projects, files, and history on this machine`", `sub:dcsT("Where {app} keeps your projects, files, and history on this machine",{app:J})`)
		case "assets/ProjectDashboard-o597fyhb.js":
			s.replace("`Open project ${_}`", `dcsT("Open project {name}",{name:_})`)
			s.labels("Failed to delete project", "Couldn't unarchive project", "New project is unavailable right now", "No matches")
			s.countCaption("`Archived, ${y.length} ${y.length===1?\"project\":\"projects\"}`", "{n} archived projects", "y.length")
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

// The session menu reuses these summaries for both disabled rows and submenus.
// Localize only the fallback, never a model or specialist's actual display name.
func sessionCaptions(s *script) {
	// Unsaved tabs survive a language reload. Only refresh their generated
	// placeholder, keeping all saved session titles and custom draft names.
	const draft = "const{pane:T,...N}=C;return{...N,kind:\"session\",id:E,"
	s.replace(draft, `const{pane:T,...N}=C;
 if(N.rootFrameId===null && (N.title==="New session" || N.title===`+strconv.Quote(catalogs["zh-Hans"]["New session"])+`)) N.title=dcsT("New session");
 return{...N,kind:"session",id:E,`)
	// The command links are parsed by the composer. Only localize the
	// editable sentence supplied for a new draft.
	for _, prompt := range []string{"Help me create a new specialist.", "Help me create a new skill."} {
		const command = "/[Customize](customize) "
		s.replace(strconv.Quote(command+prompt), strconv.Quote(command)+"+dcsT("+strconv.Quote(prompt)+")")
	}
	s.replace(`y=u?"Sending…":g?"Send as side chat":"Send",`, `y=dcsT(u?"Sending…":g?"Send as side chat":"Send"),`)
	s.replace(`Ve=e.reviewerModel==null?"Default":`, `Ve=e.reviewerModel==null?dcsT("Default"):`)
	s.replace(`et=Fe==="OPERON"?"Default":`, `et=Fe==="OPERON"?dcsT("Default"):`)
	s.replace(`if(Te===null)return"Default";const _e=ct.find`, `if(Te===null)return dcsT("Default");const _e=ct.find`)
	s.replace(`content:"Model the Reviewer uses for background review"`, `content:dcsT("Model the Reviewer uses for background review")`)
	s.replace(`o.reason:"Can't change after the session has started"`, `o.reason:dcsT("Can't change after the session has started")`)
	s.replace(`reason:"Can't change after the session has started"`, `reason:dcsT("Can't change after the session has started")`)
	s.labels("A saved agent configuration — route this session to one", "Run code locally or on an SSH host",
		"Can't change on this session", "Let this session use the machine's GPU", "Fixed once the session starts",
		"GPU access is set when the session starts — start a new session to change it")
}

// These breadcrumbs are returned from a switch, outside presentation props.
// Keep the branches that return a saved name or label verbatim.
func breadcrumbCaptions(s *script) {
	for _, pair := range [][2]string{{"editingId", "specialist"}, {"editingName", "skill"}, {"categoryId", "category"}} {
		values := `e.` + pair[0] + `?"Edit ` + pair[1] + `":"New ` + pair[1] + `"`
		s.replace("return "+values, "return dcsT("+values+")")
	}
	for _, key := range []string{"Add connector", "Import from GitHub", "Add SSH host", "Connect Modal"} {
		s.replace(`return"`+key+`";`, `return dcsT("`+key+`");`)
	}
}

func workspaceCaptions(s *script) {
	// Both the collapsed and expanded bookmark badges announce the same counts.
	const badge = "`${i} new ${i===1?\"bookmark\":\"bookmarks\"} from Claude, ${o} total — open list`:`${o} ${o===1?\"bookmark\":\"bookmarks\"} — open list`"
	for _, suffix := range []string{`,"data-testid":"bookmarks-dock-badge"`, ",className:"} {
		s.replace(badge+suffix, `dcsT("{added} new from the assistant, {total} bookmarks in all. Open list",{added:i,total:o}):dcsT("Open bookmarks ({total})",{total:o})`+suffix)
	}
	s.replace("jmn=`Hi, let's set Claude up for your science.\n\nClaude works best when it understands what you research and how you research it.`",
		`jmn=dcsT("Let’s set up your research workspace. What do you study, and which methods do you use?")`)
	s.replace("can check billing and seats in Claude on the web.", "can check billing and seats on claude.ai.")

	s.labels("Claude is at capacity — retrying", "Claude is temporarily unavailable — retrying",
		"Claude bookmarks key results and decisions while it works. Click one to jump there.",
		"A pull of Claude's into a folder you shared may have stopped halfway: run git status there to see which files changed",
		"A remembered Allow lets Claude and its helpers run later code on this computer without asking.",
		"A grant lets Claude and its helpers run later code on this computer without asking",
		"That code was issued for an earlier sign-in attempt. Open Claude on the web again to get a fresh code, then paste the new one.",
		"Use Claude models with fewer life sciences restrictions.", "You can still use Claude for everyday tasks like writing and coding.",
		" · transcribed by your Claude account", " · browser transcription (fallback — toggle to retry Claude voice)",
		"Uploads this skill to your Claude account. Other Claude apps you use can load it from there, and any agent here can load it in future sessions.",
		"This skill may declare hooks: commands that other Claude apps can run on your computer when they load it. Read the hooks section above before allowing.")
	s.replace(`e.code?"This code":"Claude"`, `e.code?"This code":"The agent"`)
	s.replace("headline:`Claude has a question about ${l}`", `headline:dcsT("Question about {name}",{name:l})`)
	s.replace("e4e=`Claude can ${kO.replaceAll(\" here\",\" there\")}`", `e4e=dcsT("The agent can list and read files in shared folders and use many sign-ins and keys saved there, including those in Git repositories.")`)
	s.replace("`${oX} Auto mode doesn't check files that Claude saves into your folders.`", `oX+" "+dcsT("Auto mode doesn’t check files the agent saves in your folders.")`)
	// Keep the two interpolated warnings separate from the static description.
	s.replace("w1n=`Python, R, shell and PowerShell", `w1n=dcsT("Python, R, shell and PowerShell`)
	s.replace("Auto mode doesn't check them. ${r4e} ${iX}`", `Auto mode doesn't check them.")+" "+r4e+" "+iX`)
	s.replace("`Claude pulled ${fe(ne.pulled.commits,", "`The agent pulled ${fe(ne.pulled.commits,")
	s.replace(" changed both on GitHub and by Claude`", " changed both on GitHub and by the agent`")
}

// These formatters build captions outside JSX. Keep the original number
// formatting and plural rules for English. Never translate a tool's output.
func activityCaptions(s *script) {
	for _, name := range []string{"cf", "fme"} {
		s.replace(name+"=(e,t)=>`${e.toLocaleString()} ${t}${e===1?\"\":\"s\"}`",
			name+`=(e,t)=>globalThis.dcsCount(e,t)`)
	}
	s.replace(`return l===1?c:u.replace("{n}",String(l))`, `return dcsT(l===1?c:u,{n:l})`)
	s.replace("s>0&&r.push(`+${s} more`);const o=r.join(\", \")", `s>0&&r.push(dcsT("+{n} more",{n:s}));const o=r.join(document.documentElement.lang==="zh-Hans"?"，":", ")`)
	s.replace("n.push(`${t.length} failed`)", `n.push(dcsT("{n} failed",{n:t.length}))`)
	s.replace(`children:[e.length," step",e.length===1?"":"s"]`, `children:cf(e.length,"step")`)
	s.replace("sub:`Agent can ${kO}`", `sub:dcsT("Agent can list and read files in this folder and use many sign-ins and keys saved here, including those in Git repositories.")`)
	s.countCaption("`${t.childCount} ${t.childCount===1?\"subagent\":\"subagents\"}`", "{n} subagents", "t.childCount")
	s.replace(`M=e==="executing"?"Executing code":`, `M=e==="executing"?dcsT("Executing code"):`)
	s.replace("t.length?`Waiting on ${t.join(\" and \")}`:\"Waiting\"", `dcsT(t.length?"Waiting on "+t.join(" and "):"Waiting")`)
	s.replace("`Ready to continue on ${n.pickedModelLabel}.`", `dcsT("Ready to continue on {model}.",{model:n.pickedModelLabel})`)
	s.replace("return`${t.verb} ${n} ${t.noun}?`", `if(document.documentElement.lang==="zh-Hans")return t.verb+t.noun+"吗？";return`+"`${t.verb} ${n} ${t.noun}?`")
	s.replace("`Open session: ${P}${O?\" — needs your input\":E?\" — working\":R?\" — failed\":\"\"}`",
		`dcsT("Open session: {title}{status}",{title:P,status:O?dcsT(" — needs your input"):E?dcsT(" — working"):R?dcsT(" — failed"):""})`)
	for _, key := range []string{"Finished", "Stopped with an error", "Needs your input", "Needs your approval", "Has a plan ready for review"} {
		s.replace("return"+strconv.Quote(key), "return dcsT("+strconv.Quote(key)+")")
	}
	s.replace(`awaiting_plan:"Has a plan ready for review",awaiting_approval:"Needs your approval"`, `awaiting_plan:dcsT("Has a plan ready for review"),awaiting_approval:dcsT("Needs your approval")`)
	s.replace(`confirm:"Set default"`, `confirm:dcsT("Set default")`)
	s.replace(`confirm:"Set for this session"`, `confirm:dcsT("Set for this session")`)
	s.replace(`completed:"Finished",failed:"Stopped with an error",awaiting_input:"Needs your input"`, `completed:dcsT("Finished"),failed:dcsT("Stopped with an error"),awaiting_input:dcsT("Needs your input")`)
	s.labels("Waiting for your approval", "Reviewing", "Running a tool", "Writing a tool call",
		"Connection issue — retrying", "Response truncated — continuing", "Response truncated — ending turn", "Resuming thinking", "Ending turn", "Usage limit reached — pausing", "Retrying",
		"This session was stopped.", "This session was interrupted by a restart.", "Ready to continue.", "This session was interrupted.",
		"Not yet reviewed", "Review in progress", "Review inconclusive", "Review found issues", "Review passed",
		"Assistant needs your input", "Response complete", "Session failed",
		"Run Python code?", "Run R code?", "Run a shell command?", "Run a PowerShell command?",
		"Python cells", "R cells", "Shell commands", "PowerShell commands", "Set up a conda environment?",
		"Install packages?", "Uninstall packages?", "Install or update packages?", "Run pip from this environment to list its packages?")
}

func mainScript(s *script) {
	sessionCaptions(s)
	activityCaptions(s)
	breadcrumbCaptions(s)
	workspaceCaptions(s)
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

// Keep the source template for the English singular and plural variants.
func (s *script) countCaption(source, key, count string) {
	s.replace(source, `document.documentElement.lang==="zh-Hans"?dcsT(`+strconv.Quote(key)+`,{n:`+count+`}):`+source)
}

// These standalone display labels have a known occurrence count in the
// pinned chunk. A change in that count must be reviewed before rewriting.
func (s *script) repeatedLabel(key string, count int) {
	if s.err != nil {
		return
	}
	quoted := strconv.Quote(key)
	if strings.Count(s.text, quoted) != count {
		s.err = fmt.Errorf("%s: expected %d occurrences of %q", s.name, count, key)
		return
	}
	s.text = strings.ReplaceAll(s.text, quoted, "dcsT("+quoted+")")
}

func (s *script) labels(keys ...string) {
	for _, key := range keys {
		s.repeatedLabel(key, 1)
	}
}

func settings(s *script) {
	s.labels("Turn on to keep using Claude if you hit a limit.")
	s.replace("`Used when ${R} asks for a sign-in. Stored encrypted on this device and never visible to code Claude runs.`",
		`dcsT("Used to sign in to {mirror}. Credentials are encrypted on this device and hidden from code run by the agent.",{mirror:R})`)
	s.replace("`Your mirror (${i.join(\", \")}) is configured over http://, and credentials are never sent over an unencrypted connection — so this sign-in will not be used until the mirror URL is https://. Stored encrypted on this device and never visible to code Claude runs.`",
		`dcsT("Your mirror ({mirror}) uses HTTP. Credentials are never sent over an unencrypted connection. This sign-in will only be used after you switch the mirror to HTTPS. Credentials are encrypted on this device and hidden from code run by the agent.",{mirror:i.join(", ")})`)
	s.replace("`${t} Add a domain to let Claude's code fetch data or call APIs from it without asking each time.`",
		`t+" "+dcsT("Add a domain to let Claude's code fetch data or call APIs from it without asking each time.")`)
	s.labels("Pinned sessions are visible across projects", "Not set", "Removed", "Shared", "Shared (re-ask pending)", "Declined",
		"Connected directly", "Not configured — packages come from the public hosts (conda.anaconda.org, pypi.org)")
	s.replace("heading:`${De} domains`,sub:Mt", `heading:dcsT("{app} domains",{app:De}),sub:dcsT(Mt)`)
	s.replace("j?`${m.label} (required)`:u?m.label:`${y?\"Disable\":\"Enable\"} ${m.label}`", `u&&!j?dcsT(m.label):dcsT(j?"{0} (required)":y?"Disable {0}":"Enable {0}",[dcsT(m.label)])`)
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
