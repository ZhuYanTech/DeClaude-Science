package shell

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestLanguagePreference(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		preferred []string
		want      string
	}{
		{nil, "en"}, {[]string{"de-DE", "fr"}, "en"}, {[]string{"en-US", "zh-Hans"}, "en"},
		{[]string{"zh_CN"}, "zh-Hans"}, {[]string{"fr", "zh-Hant-TW", "en"}, "zh-Hans"},
	} {
		got := ReadLanguage(dir, tc.preferred)
		if got.Preference != "system" || got.Code() != tc.want {
			t.Fatal(tc, got)
		}
	}
	lang := ReadLanguage(dir, []string{"en-SG"})
	request := func(body string, code int) Language {
		t.Helper()
		w := httptest.NewRecorder()
		lang.ServeHTTP(w, httptest.NewRequest("POST", "/language", strings.NewReader(body)))
		var result Language
		if w.Code != code || json.Unmarshal(w.Body.Bytes(), &result) != nil || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s → %d %s", body, w.Code, w.Body)
		}
		return result
	}
	request(`{"action":"set","preference":"zh-Hans"}`, 200)
	if st, err := os.Stat(lang.file); err != nil || st.Mode().Perm() != 0600 {
		t.Fatal(st, err)
	}
	for _, body := range []string{`{}`, `{"action":"set","preference":"es"}`, `{"action":"set","preference":"en","extra":true}`, `{"action":"set","preference":"en"}{}`, strings.Repeat("x", 513)} {
		request(body, 400)
	}
	restored := ReadLanguage(dir, []string{"en-US"})
	if restored.Code() != "zh-Hans" || request(`{"action":"status"}`, 200).Preference != "zh-Hans" {
		t.Fatal("lost manual preference")
	}
	if !strings.Contains(restored.StartupHTML(), `lang="zh-Hans"`) || !strings.Contains(restored.StartupHTML(), "正在初始化工作区…") ||
		restored.Progress("Downloading Claude Science from npm\n99 / 198 MiB · 50%") != "正在从 npm 下载 Claude Science\n99 / 198 MiB · 50%" ||
		restored.Progress("Installing v1.2.3") != "正在安装 v1.2.3" {
		t.Fatal("startup localization failed")
	}
	request(`{"action":"set","preference":"en"}`, 200)
	if ReadLanguage(dir, []string{"zh"}).Code() != "en" {
		t.Fatal("system overrode manual English")
	}
	request(`{"action":"set","preference":"system"}`, 200)
	if ReadLanguage(dir, []string{"zh"}).Code() != "zh-Hans" {
		t.Fatal("did not resume following system")
	}
	if err := os.WriteFile(lang.file, []byte(`"unknown"`), 0600); err != nil {
		t.Fatal(err)
	}
	if ReadLanguage(dir, nil).Preference != "system" {
		t.Fatal("invalid choice accepted")
	}
	if err := os.Chmod(lang.file, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lang.file, []byte(`"zh-Hans"`), 0644); err != nil {
		t.Fatal(err)
	}
	if ReadLanguage(dir, nil).Preference != "system" {
		t.Fatal("insecure file accepted")
	}
}

func TestLanguageCatalogs(t *testing.T) {
	fields := regexp.MustCompile(`\{[a-zA-Z0-9_]+\}`)
	for code, table := range catalogs {
		for source, text := range table {
			src, dst := fields.FindAllString(source, -1), fields.FindAllString(text, -1)
			slices.Sort(src)
			slices.Sort(dst)
			if source == "" || text == "" || !slices.Equal(src, dst) {
				t.Errorf("%s: %s → %s", code, source, text)
			}
		}
	}
	for _, key := range []string{"Settings", "General", "Language", "Follow system", "Display language", "Apply and reload",
		"Use intent", "Notifications", "Appearance", "About", "Licensing", "Model", "Model library", "New project", "New session",
		"Files", "Search", "Ask each time", "Connectors", "Skills", "Compute", "Permissions", "Storage", "Credentials", "Save",
		"Memory", "Nucleotide", "Genome browser (sandboxed)", "MSA viewer (sandboxed)", "Loading structure...", "Reasoning effort"} {
		if catalogs["zh-Hans"][key] == "" {
			t.Error("missing", key)
		}
	}
	t.Logf("%d Chinese entries, %d English overrides", len(catalogs["zh-Hans"]), len(catalogs["en"]))
}

func TestComponentCaptions(t *testing.T) {
	const program = `const name = "Settings", model = "Save", value = "General", file="/tmp/Save.txt";
 const ui = {icon:"Settings",id:"Save",name,model,value,file, title:"Settings",label:value==="General"?"General":"Files",
 children:["Save",name,model,"BRCA1",file, {children:value}],placeholder:"Search", nested:{label:"Unmapped"}, "aria-label":"Settings"};
 const example = "children:\"Save\"";`
	web := map[string][]byte{"assets/ProjectDashboard-pinned.js": []byte(program), "vendor/test.js": []byte(program), "assets/vendor-x.js": []byte(program), "assets/ProjectDashboard-pinned.js.br": {1}, "assets/ProjectDashboard-pinned.js.gz": {1}}
	if err := translateComponents(web); err != nil {
		t.Fatal(err)
	}
	if string(web["vendor/test.js"]) != program || string(web["assets/vendor-x.js"]) != program || len(web) != 3 {
		t.Fatal("changed vendor or left compressed copies")
	}
	src := string(web["assets/ProjectDashboard-pinned.js"])
	if strings.Count(src, "globalThis.dcsT(") != 6 {
		t.Fatal(src)
	}
	for _, choice := range []string{"zh-Hans", "en"} {
		tables, _ := json.Marshal(catalogs)
		before, _, _ := strings.Cut(bootstrap, "globalThis.dcsSettings")
		command := exec.Command("node", "--input-type=module")
		command.Stdin = strings.NewReader(`import assert from "node:assert/strict";
 const document={documentElement:{lang:"` + choice + `"}};` + strings.NewReplacer("__LANGUAGE__", "{}", "__CATALOGS__", string(tables)).Replace(before) + src + `
 const zh=document.documentElement.lang==="zh-Hans";
 assert.equal(ui.title,zh?"设置":"Settings");
 assert.equal(ui.label,zh?"通用":"General");
 assert.equal(ui.icon,"Settings");
 assert.equal(ui.id,"Save");
 assert.equal(ui.nested.label,"Unmapped");
 assert.deepEqual(ui.children,[zh?"保存":"Save","Settings","Save","BRCA1","/tmp/Save.txt",{children:"General"}]);
 assert.equal(dcsT("Open project {name}",{name:"Save"}),zh?"打开项目 Save":"Open project Save");
 assert.equal(dcsT("toString"),"toString");`)
		if out, err := command.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out[max(0, len(out)-650):])
		}
	}
}

func TestAdapterLanguage(t *testing.T) {
	cmd := exec.Command("node", "--input-type=commonjs")
	cmd.Env = append(os.Environ(), "DCS_HOME="+t.TempDir())
	cmd.Stdin = bytes.NewReader(append(desktopScript(Language{Preference: "en"}), []byte(`
const assert=require('node:assert/strict');
assert.equal(list().models.anthropic[0].name,'Configure a model in Settings');
module.exports.useLanguage({preference:'system', system:'zh-Hans'});
const m=list().model_selector.catalog.models[0];
assert.equal(m.name,'请先在设置中配置模型');
assert.equal(m.thinking.effort_options[2].name,'高');
assert.equal(m.thinking.effort_options[2].id,'high');
fs.writeFileSync(path.join(home,'declaude-models.json'),JSON.stringify([{id:"Save",name:"Settings",model:"BRCA1"}]),{mode:0o600});
assert.deepEqual(list().models.anthropic,[{id:"Save",name:"Settings"}]);`)...))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out[max(0, len(out)-650):])
	}
}
