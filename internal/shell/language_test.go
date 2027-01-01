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

// English is also the source language. A missing override silently exposes
// the original wording, even when the Chinese entry is correct.
func TestWorkspaceWording(t *testing.T) {
	en := Language{Preference: "en"}
	zh := Language{Preference: "zh-Hans"}
	for _, tc := range []struct{ key, english, chinese string }{
		{"Chat with Claude", "Create in a session", "通过会话创建"},
		{"Instructions for Claude", "Project instructions", "项目指令"},
		{"Default", "Default", "默认"},
		{"New category", "New category", "新建分类"},
		{"Off = saved and searchable, but never auto-injected into Claude's context", "When off, you can still save and search notes, but they won’t be added to the session context automatically.", "关闭后仍可保存和搜索笔记，但笔记不会自动加入会话上下文。"},
	} {
		if got := en.Text(tc.key); got != tc.english {
			t.Errorf("en %q: %s", tc.key, got)
		}
		if got := zh.Text(tc.key); got != tc.chinese {
			t.Errorf("zh %q: %s", tc.key, got)
		}
	}
	brand := regexp.MustCompile(`\bClaude\b`)
	for key := range catalogs["zh-Hans"] {
		for _, lang := range []Language{en, zh} {
			// The runtime's actual name stays visible in About and installation messages.
			if text := lang.Text(key); brand.MatchString(strings.ReplaceAll(text, "Claude Science", "")) {
				t.Errorf("%s: unexpected assistant name in %q", lang.Code(), text)
			}
		}
	}
	for _, name := range []string{"DeClaude Science", "Claude Science", "Claude Sonnet 5", "claude.ai", "/tmp/Claude/Default.txt"} {
		if en.Text(name) != name || zh.Text(name) != name {
			t.Errorf("unexpected name change: %s", name)
		}
	}
}

func TestScopedCaptionConstants(t *testing.T) {
	const input = `const h9t="Default",profile="Default";function nested(){const h9t="Default";return h9t}
 const item={id:"Default",value:"Default",name:"Claude",label:profile,checked:profile==="Default"};`
	for _, test := range []struct{ module, want string }{
		{"index-hy9frvzd", strings.Replace(input, `h9t="Default"`, `h9t=globalThis.dcsT("Default")`, 1)},
		{"ProjectSettings", input},
	} {
		actual, err := translateScript(test.module, []byte(input))
		if err != nil || string(actual) != test.want {
			t.Fatalf("%s: %v %s", test.module, err, actual)
		}
	}
}

func TestSessionPresentation(t *testing.T) {
	const program = "const a={jsx:(type,props)=>props}, Yr=0, Other=0, rge=\"Session tools moved up here\", raw={content:'Session menu',text:filename};" +
		"const menu=a.jsx(Yr,{content:'Session menu','aria-label':'Session menu'}),data=a.jsx(Other,{content:'Session menu'});" +
		"const label={title:`Preview ${filename}`,children:`Row ${++reads}, column ${model}`,id:`Preview ${filename}`,description:`Unknown ${model}`};" +
		"const dialog=({cancelLabel:s='Cancel',id='Cancel'})=>[s,id];"
	src, err := translateScript("index-hy9frvzd", []byte(program))
	if err != nil {
		t.Fatal(err)
	}
	tables, _ := json.Marshal(catalogs)
	before, _, _ := strings.Cut(bootstrap, "globalThis.dcsSettings")
	cmd := exec.Command("node", "--input-type=module")
	cmd.Stdin = strings.NewReader(`import assert from 'node:assert/strict';
const document={documentElement:{}},filename="Save {0}.csv",model="Default";
` + strings.NewReplacer("__LANGUAGE__", "{}", "__CATALOGS__", string(tables)).Replace(before) + `
for(const zh of [true,false]){
 document.documentElement.lang=zh?"zh-Hans":"en";
 let reads=0;
` + string(src) + `
 assert.equal(rge,zh?"会话工具已移到右上角":"Session tools moved up here");
 assert.equal(menu.content,zh?"会话菜单":"Session menu");
 assert.equal(menu['aria-label'],menu.content);
 assert.equal(data.content,"Session menu");
 assert.deepEqual(raw,{content:"Session menu",text:filename});
 assert.equal(label.title,zh?"预览 Save {0}.csv":"Preview Save {0}.csv");
 assert.equal(label.children,zh?"第 1 行，第 Default 列":"Row 1, column Default");
 assert.equal(reads,1);
 assert.equal(label.id,"Preview Save {0}.csv");
 assert.equal(label.description,"Unknown Default");
 assert.deepEqual(dialog({}),[zh?"取消":"Cancel","Cancel"]);
 assert.deepEqual(dialog({cancelLabel:"Save"}),["Save","Cancel"]);
 assert.equal(dcsCount(1,"row"),zh?"1 行":"1 row");
 assert.equal(dcsCount(13,"column"),zh?"13 列":"13 columns");
 assert.equal(dcsCount(0,"step"),zh?"0 步":"0 steps");
 assert.equal(dcsT("ran {n} commands",{n:4}),zh?"运行了 4 条命令":"ran 4 commands");
}`)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s\n%v: %s", src, err, out[max(0, len(out)-800):])
	}
}

func TestAboutDescription(t *testing.T) {
	raw, err := os.ReadFile("../../npm/package.json")
	if err != nil {
		t.Fatal(err)
	}
	var pkg struct{ Description string }
	if err := json.Unmarshal(raw, &pkg); err != nil {
		t.Fatal(err)
	}
	for key, translation := range catalogs["zh-Hans"] {
		if translation == pkg.Description && strings.Contains(panel, key) && strings.Contains(key, "Claude Science 0.1.76") {
			return
		}
	}
	t.Fatal("About must use the same Chinese description as the npm package")
}
