package shell

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image/png"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestUpdatePanel(t *testing.T) {
	rendered := strings.ReplaceAll(panel, "__VERSION__", Version)
	if !strings.Contains(rendered, Title) || !strings.Contains(rendered, "Update and restart") ||
		!strings.Contains(rendered, "Automatic updates") || !strings.Contains(rendered, "releases/tag/v") {
		t.Fatal("incomplete update panel")
	}
}

func TestPinnedAssets(t *testing.T) {
	if _, err := os.Stat(Source); errors.Is(err, os.ErrNotExist) {
		t.Skip("requires Claude Science 0.1.76 installed in /Applications")
	}
	raw, err := readInstalled(Source)
	if err != nil {
		t.Fatal(err)
	}
	if err := adaptEntry(raw); err != nil {
		t.Fatal(err)
	}
	files, err := webFiles(raw, Language{Preference: "system", System: "en"})
	if err != nil {
		t.Fatal(err)
	}
	scripts := map[string][]byte{"adapter": desktopScript(Language{}), "entry": raw[entryStart:entryEnd]}
	total, templates := 0, 0
	for name, data := range files {
		if !strings.HasSuffix(name, ".js") {
			continue
		}
		count := bytes.Count(data, []byte("globalThis.dcsT("))
		dynamic := bytes.Count(data, []byte("globalThis.dcsTemplate`"))
		if count == 0 && dynamic == 0 && !bytes.Contains(data, []byte("dcsT(")) && name != "assets/dcs-language.js" {
			continue
		}
		if files[name+".br"] != nil || files[name+".gz"] != nil {
			t.Fatal("stale compressed file", name)
		}
		total += count
		templates += dynamic
		scripts[strings.TrimSuffix(name, ".js")] = data
	}
	if len(scripts) < 50 || total < 3000 || templates < 100 || !bytes.Contains(files["index.html"], []byte(Title)) || !bytes.Contains(files["index.html"], []byte("assets/dcs-language.js")) {
		t.Fatal("missing localized modules, title or bootstrap", len(scripts), total)
	}
	t.Logf("%d static UI references, %d templates in %d modules", total, templates, len(scripts)-3)
	checkBrand(t, files, scripts["assets/index-hy9frvzd"])
	main := string(scripts["assets/index-hy9frvzd"])
	for _, marker := range []string{
		`rge=globalThis.dcsT("Session tools moved up here")`,
		`Ngn=globalThis.dcsT("Plan, subagents, compute, notebook, and bookmarks`,
		`Rpe=globalThis.dcsT("Open the live kernel notebook`,
		`J7t=globalThis.dcsT("Download artifacts")`,
		`content:globalThis.dcsT("Session menu")`,
		`"aria-label":globalThis.dcsT("Session menu")`,
		`fme=(e,t)=>globalThis.dcsCount(e,t)`,
		`cf=(e,t)=>globalThis.dcsCount(e,t)`,
		`verb:globalThis.dcsT("for this conversation")`,
		`cancelLabel:s=globalThis.dcsT("Cancel")`,
		`dcsT("Waiting for your approval")`,
		`e.reviewerModel==null?dcsT("Default"):`,
		`Fe==="OPERON"?dcsT("Default"):`,
		`e.badge.message==="Default"`,
		`"/[Customize](customize) "+dcsT("Help me create a new specialist.")`,
		`"/[Customize](customize) "+dcsT("Help me create a new skill.")`,
		`children:globalThis.dcsT("Default")`,
		`N.rootFrameId===null && (N.title==="New session"`,
	} {
		if !strings.Contains(main, marker) {
			t.Errorf("session menu or default changed: %s", marker)
		}
	}
	capabilities := string(scripts["assets/CapabilitiesPage-ihqyxm3v"])
	if strings.Count(capabilities, `label:globalThis.dcsT("Chat with Claude"),icon:"Chat"`)+
		strings.Count(capabilities, `label:globalThis.dcsT("Chat with Claude"),description:`) != 2 ||
		!strings.Contains(capabilities, `children:globalThis.dcsT("Off = saved and searchable, but never auto-injected into Claude's context")`) {
		t.Fatal("missing specialist, skill or memory caption")
	}
	settings := string(scripts["assets/ControlPanelModal-eydnf6zm"])
	last := -1
	for _, marker := range []string{`title:globalThis.dcsT("Notifications")`, "e.jsx(DCSLanguage,{})", `title:globalThis.dcsT("Appearance")`, "e.jsx(Ci,{})", `title:globalThis.dcsT("Licensing")`, "e.jsx(Ei,{})"} {
		pos := strings.Index(settings, marker)
		if pos <= last || strings.Count(settings, marker) != 1 {
			t.Fatalf("general order: %s", marker)
		}
		last = pos
	}
	model := strings.Index(settings, `"settings-tab-model"`)
	if model < 0 || model >= strings.Index(settings, `["skills","connectors","agents","memory","compute"]`) ||
		!strings.Contains(settings, "Non-commercial use (default)") || !bytes.Contains(scripts["entry"], []byte(`var rHt="noncommercial";`)) {
		t.Fatal("unexpected capabilities order or licensing default")
	}
	if !bytes.Contains(files["index.html"], []byte(startupView("Loading projects…"))) {
		t.Fatal("missing startup card on the projects page")
	}
	if !bytes.Contains(scripts["assets/ProjectDashboard-o597fyhb"], []byte("if (!a || s) window.dcsLaunch?.close()")) {
		t.Fatal("dashboard handoff must be independent of model queries")
	}
	for name, script := range scripts {
		kind := "module"
		if name == "adapter" {
			kind = "commonjs"
		}
		cmd := exec.Command("node", "--input-type="+kind, "--check")
		cmd.Stdin = bytes.NewReader(script)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%s: %s", name, out[max(0, len(out)-650):])
		}
	}
	t.Logf("pinned CLI • %d web files • %d adapted scripts", len(files), len(scripts))
}

func checkBrand(t *testing.T, files map[string][]byte, main []byte) {
	t.Helper()
	for name, size := range map[string]int{"icon-192.png": 192, "icon-512.png": 512, "icon-maskable-512.png": 512} {
		img, err := png.Decode(bytes.NewReader(files[name]))
		if err != nil || img.Bounds().Dx() != size || img.Bounds().Dy() != size {
			t.Fatalf("invalid workspace icon %s: %v", name, err)
		}
		_, _, _, alpha := img.At(0, 0).RGBA()
		if (name == "icon-maskable-512.png" && alpha != 65535) || (name != "icon-maskable-512.png" && alpha != 0) {
			t.Fatalf("unexpected corner opacity in %s: %d", name, alpha)
		}
	}
	if !bytes.Equal(files["icon-192.png"], icon192) || !bytes.Equal(files["icon-512.png"], icon512) ||
		!bytes.Equal(files["icon-maskable-512.png"], maskable512) ||
		!bytes.Contains(files["favicon.svg"], []byte(base64.StdEncoding.EncodeToString(icon192))) {
		t.Fatal("workspace and launcher branding differ")
	}
	if len(files["favicon.svg.br"])+len(files["favicon.svg.gz"]) != 0 {
		t.Fatal("old compressed favicon can shadow the current logo")
	}
	if !bytes.Contains(main, []byte(`aat="./icon-192.png"`)) || bytes.Count(main, []byte(`"declaude-brand"`)) != 1 {
		t.Fatal("missing or duplicated title icon")
	}
}

func TestStartupCard(t *testing.T) {
	for name, view := range map[string]string{
		"window":     Language{}.StartupHTML(),
		"connection": startupView("Connecting to workspace…"),
		"projects":   startupView("Loading projects…"),
	} {
		for _, want := range []string{`class="dcs-card"`, `class="dcs-ring"`, `id="dcs-step"`, `id="dcs-detail"`,
			`>` + Product + `<`, `>v` + Version + `<`, `src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(icon192) + `"`} {
			if strings.Count(view, want) != 1 {
				t.Fatalf("%s: missing or repeated %.45s", name, want)
			}
		}
		if strings.Contains(view, "__STEP__") || strings.Contains(view, "data-row=") || strings.Contains(view, "h-20 w-20") {
			t.Fatalf("%s: unexpected launch markup", name)
		}
	}
}

// Run the embedded script against a deterministic clock, including a download
// that finishes before the last startup step has rotated off the screen.
func TestLaunchSequence(t *testing.T) {
	view := Language{}.StartupHTML()
	_, script, ok := strings.Cut(view, "<script>")
	if !ok {
		t.Fatal("missing progress script")
	}
	script, _, _ = strings.Cut(script, "</script>")
	cmd := exec.Command("node", "--input-type=commonjs")
	cmd.Stdin = strings.NewReader(`
const assert = require('node:assert/strict');
const window = {}, location = {protocol:'about:'};
const seen = [], detail = {}, timers = new Map();
let next = 0, removed = false;
const setTimeout = fn => { timers.set(++next, fn); return next };
const clearTimeout = id => timers.delete(id);
const document = {getElementById(id) {
  if (id === 'dcs-start') return {remove(){ removed = true }};
  if (id === 'dcs-detail') return detail;
  assert.equal(id,'dcs-step');
  return {set textContent(value) { seen.push(value) }};
}};
` + script + `
const launch = window.dcsLaunch;
launch.update('workspace','initialize');
launch.update('models','saved');
for (let n=0; n<=100; n++) launch.update('download',n+'%');
launch.update('runtime','verify');
launch.update('workspace','connect');
for (const [id, fn] of timers) { timers.delete(id); fn(); }
assert.deepEqual(seen,['initialize','saved','100%','verify','connect']);
launch.update('download','Downloading Claude Science from npm\n99.0 / 198.0 MiB · 50%');
assert.equal(seen.at(-1),'Downloading Claude Science from npm');
assert.equal(detail.textContent,'99.0 / 198.0 MiB · 50%');
launch.update('download','Downloading Claude Science from npm\n198.0 / 198.0 MiB · 100%');
assert.equal(detail.textContent,'198.0 / 198.0 MiB · 100%');
launch.update('runtime','check');
assert.equal(detail.textContent,'');
assert.equal(seen.at(-1),'check');
launch.close();
assert(removed && !window.dcsLaunch && !timers.size);
`)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}
