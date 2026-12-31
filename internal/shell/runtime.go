package shell

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Pinned macOS arm64 distribution. These byte ranges refer to the signed
// 0.1.76 (806773b6) CLI. No writes are made to the source application.
const (
	Source       = "/Applications/Claude Science.app/Contents/Resources/bin/claude-science"
	sourceHash   = "a19b46594710cb3d00192d3a66100d546f6e8d8638675d7b77001f94118494e2"
	entryStart   = 88227848
	entryEnd     = 105110352
	archiveStart = 106799255
)

func ReadSource() ([]byte, error) {
	raw, err := os.ReadFile(Source)
	if err != nil {
		return nil, errors.New("请先安装 Claude Science 0.1.76 到应用程序目录")
	}
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != sourceHash {
		return nil, errors.New("需要 Claude Science 0.1.76 (806773b6) 的 Apple Silicon 版本")
	}
	return raw, nil
}

// Build an isolated local-provider entry. The browser still exchanges the
// workspace's own single-use nonce for a session, and no cloud identity is
// asserted. Never pass workspace requests to a remote account resolver.
func adaptEntry(raw []byte) error {
	if len(raw) <= archiveStart {
		return io.ErrUnexpectedEOF
	}
	slot := raw[entryStart:entryEnd]
	s := script{name: "0.1.76 desktop entry", text: string(slot)}
	s.replace("Ft=import.meta.require;", `Ft=import.meta.require;const dcsDesktop=Ft(Ft("path").join(Ft("path").dirname(process.execPath),"desktop.cjs"));`)
	s.replace("oLt=aLt.homedir();", "oLt=process.env.DCS_HOME;")
	s.replace(`function MVd(){`, `function MVd(){return bl.join(bl.dirname(process.execPath),"web");`)
	s.replace(`e.get("/api/preferences/host-home",`, `dcsDesktop.mount(e,mN),e.get("/api/preferences/host-home",`)
	s.replace(`async resolve(e,t,n){if(this.tokenStore`, `async resolve(e,t,n){return {source:"declaude"};if(this.tokenStore`)
	s.replace(`e.get("/api/auth/status",async(n)=>{`, `e.get("/api/auth/status",async(n)=>{e.getUser(n);return {api_mode:true,authenticated:false,provider:"api",restart_pending:false,reauth_required:false,dangerously_skip_approvals:e.ctx.dangerouslySkipApprovals};`)
	s.replace(`return cD(this.services.providers,()=>this._executeRequestInner(e))`, `return dcsDesktop.withModel(e.model,()=>cD(this.services.providers,()=>this._executeRequestInner(e)))`)
	s.replace(`_effectiveEffort(){let e=this.state.effort??void 0`, `_effectiveEffort(){let e=this.state.effort??dcsDesktop.effort()`)
	// Keep the native file format and generation of private data-dir keys.
	s.replace(`function dbo(e,t=Yfl(Or.join(e,"encryption.key")),n=[]){`, `function dbo(e,t=null,n=[]){`)
	// The desktop workbench does not provision bundled environments on launch.
	s.replace(`supportsLocal(){return!0}supportsBundled(){return!0}`, `supportsLocal(){return true}supportsBundled(){return false}`)
	s.replace(`function sE(e,t){let n;`, `function sE(e,t){if(!e||BVl(e)===undefined)return 8192;let n;`)
	s.replace(`function YNn(e){`, `function YNn(e){return;`)
	s.replace(`v.startSkeletonProvisioning(),ZIn(`, `ZIn(`)
	s.replace(`async ensureDefaultEnvironments(e){`, `async ensureDefaultEnvironments(e){return;`)
	s.replace(`e.post("/daemon/shutdown",async(n,r)=>{`, `e.post("/daemon/shutdown",async(n,r)=>{if(TVe(e)||wyo(e))return r.code(409).send({ok:false});`)
	for _, piece := range []struct{ from, to, body string }{
		{"function U2(e,t){", "function sJl(e){", "function U2(){return dcsDesktop.connect(mHn)}"},
		{"function KA(e,t,n,r,o){", "function FVl(e,t,n){", "function KA(){return dcsDesktop.model()}"},
		{"async function Vln(e,t){", "function tyt(){", "async function Vln(e,t){ln(x1s.extend({user:Cn}),t);return dcsDesktop.list()}"},
		{"async function _$i(e,t){", "async function y$i(e,t){", "async function _$i(e,t){return dcsDesktop.select(ln(v1s.extend({user:Cn}),t))}"},
		{"function Q7f(e,t,n){", "function sul(e,t){", `function Q7f(){return '<script>addEventListener("DOMContentLoaded",()=>document.querySelector("#op-signin form")?.requestSubmit(),{once:true})</script>'}`},
	} {
		s.cut(piece.from, piece.to)
		s.replace(piece.to, piece.body+piece.to)
	}
	if s.err != nil {
		return s.err
	}
	if len(s.text) > len(slot) {
		return errors.New("内核入口超过原始长度")
	}
	copy(slot, s.text+strings.Repeat(" ", len(slot)-len(s.text)))
	return nil
}

func webFiles(raw []byte) (map[string][]byte, error) {
	if len(raw) <= archiveStart {
		return nil, io.ErrUnexpectedEOF
	}
	reader, err := gzip.NewReader(bytes.NewReader(raw[archiveStart:]))
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	reader.Multistream(false)
	archive := tar.NewReader(reader)
	web := map[string][]byte{}
	for {
		header, err := archive.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		key, ok := strings.CutPrefix(header.Name, "./web-dist/")
		if !ok || header.Typeflag != tar.TypeReg {
			continue
		}
		if !fs.ValidPath(key) || web[key] != nil {
			return nil, errors.New("异常前端资源路径")
		}
		web[key], err = io.ReadAll(archive)
		if err != nil {
			return nil, err
		}
	}
	if err := customize(web); err != nil {
		return nil, err
	}
	return web, nil
}

func Build(dir string) error {
	raw, err := ReadSource()
	if err != nil {
		return err
	}
	if err := adaptEntry(raw); err != nil {
		return err
	}
	web, err := webFiles(raw)
	if err != nil {
		return err
	}
	for name, data := range web {
		dest := filepath.Join(dir, "web", name)
		if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			return err
		}
		if err := os.WriteFile(dest, data, 0600); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "desktop.cjs"), []byte(adapter+"\n"+routes), 0600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "claude-science"), raw, 0700)
}
