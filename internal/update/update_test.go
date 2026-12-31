package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ZhuYanTech/CS-Manager/declaude-science/internal/shell"
)

type transport func(r *http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func fixture(version string, body []byte) release {
	r := release{Name: packageName, Version: version}
	r.Dist.Tarball = registry + packageName + "/-/declaude-science-" + version + ".tgz"
	sum := sha512.Sum512(body)
	r.Dist.Integrity = "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
	return r
}

func serve(r release, body []byte) transport {
	return func(req *http.Request) (*http.Response, error) {
		var b []byte
		switch req.URL.String() {
		case latestURL:
			b, _ = json.Marshal(r)
		case r.Dist.Tarball:
			b = body
		default:
			return nil, errors.New("unexpected URL")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(b))}, nil
	}
}

func request(t *testing.T, s *Service, command string, code int) state {
	t.Helper()
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("POST", "/updates", strings.NewReader(command)))
	var st state
	if w.Code != code || json.Unmarshal(w.Body.Bytes(), &st) != nil {
		t.Fatalf("%s: %d %s", command, w.Code, w.Body)
	}
	return st
}

func settled(t *testing.T, s *Service) state {
	t.Helper()
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); {
		st := request(t, s, `{"action":"status"}`, 200)
		if st.Phase != "checking" && st.Phase != "installing" {
			return st
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("operation did not finish")
	return state{}
}

func TestChecks(t *testing.T) {
	s := New(t.Context(), t.TempDir(), nil, nil)
	s.current = "0.1.9"
	if s.Startup(nil) || s.state.Auto {
		t.Fatal("auto-update enabled by default")
	}
	request(t, s, `{"action":"install","version":"0.1.10"}`, 400)
	request(t, s, `{"action":"check","url":"https://example.org"}`, 400)
	for _, v := range []string{"0.1.8", "0.1.9", "0.1.10"} {
		s.client.Transport = serve(fixture(v, nil), nil)
		request(t, s, `{"action":"check"}`, 200)
		st := settled(t, s)
		if v != "0.1.10" && st.Phase != "current" || v == "0.1.10" && st.Phase != "available" {
			t.Fatal(st)
		}
	}
	request(t, s, `{"action":"install","version":"0.1.11"}`, 400)
	s.client.Transport = serve(fixture("0.1.11", nil), nil)
	request(t, s, `{"action":"install","version":"0.1.10"}`, 200)
	if st := settled(t, s); st.Latest != "0.1.11" || st.Phase != "available" {
		t.Fatal("should require confirmation of changed version", st)
	}
	request(t, s, `{"action":"auto","enabled":true}`, 200)
	next := New(t.Context(), filepath.Dir(s.file), nil, nil)
	next.client.Transport = serve(fixture(shell.Version, nil), nil)
	if !next.state.Auto || next.Startup(func(string) {}) || next.state.Phase != "current" {
		t.Fatal(next.state)
	}
	request(t, next, `{"action":"auto","enabled":false}`, 200)
	if New(t.Context(), filepath.Dir(s.file), nil, nil).state.Auto {
		t.Fatal("could not disable")
	}
}

func TestRejectsUntrustedPackage(t *testing.T) {
	ctx := t.Context()
	c := &http.Client{}
	for _, change := range []func(*release){
		func(r *release) { r.Name = "other" },
		func(r *release) { r.Version = "1.2.3-alpha" },
		func(r *release) { r.Dist.Tarball = "https://example.org/foreign.tgz" },
		func(r *release) { r.Dist.Integrity = "sha512-invalid" },
	} {
		r := fixture("1.2.3", nil)
		change(&r)
		c.Transport = serve(r, nil)
		if _, err := latest(ctx, c); err == nil {
			t.Fatal("accepted invalid metadata")
		}
	}
	r := fixture("1.2.3", nil)
	c.Transport = serve(r, []byte("corrupt"))
	if !errors.Is(r.install(ctx, c, filepath.Join(t.TempDir(), bundle), "1.2.2", nil), invalidPackage) {
		t.Fatal("corrupt download")
	}
	for _, name := range []string{"../escaped", "Contents/../../other", executable} {
		var raw bytes.Buffer
		gz := gzip.NewWriter(&raw)
		tw := tar.NewWriter(gz)
		h := &tar.Header{Name: "package/" + bundle + "/" + name, Typeflag: tar.TypeReg}
		if name == executable {
			h.Typeflag, h.Linkname = tar.TypeSymlink, "/tmp"
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		tw.Close()
		gz.Close()
		if !errors.Is(unpack(raw.Bytes(), t.TempDir(), "1.2.3"), invalidPackage) {
			t.Fatal(name)
		}
	}
}

// Exercise the same .tgz that will be published. A temporary copy marked
// 0.0.0 serves as the installed bundle. Do not change the user's application.
func TestPackage(t *testing.T) {
	path := os.Getenv("DCS_PACKAGE")
	if path == "" {
		t.Skip("run make package")
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	target := filepath.Join(root, bundle)
	if err := unpack(body, target, shell.Version); err != nil {
		t.Fatal(err)
	}
	const old = "0.0.0"
	for _, command := range [][]string{
		{"/usr/bin/plutil", "-replace", "CFBundleShortVersionString", "-string", old, filepath.Join(target, "Contents/Info.plist")},
		{"/usr/bin/codesign", "--force", "--sign", "-", target},
	} {
		if out, err := exec.Command(command[0], command[1:]...).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	busy := true
	restarted := make(chan bool, 1)
	s := New(t.Context(), root, func(context.Context) error {
		if busy {
			return errors.New("active tasks")
		}
		return nil
	}, func() { restarted <- true })
	s.target = func() (string, error) { return target, nil }
	s.current = old
	s.client.Transport = serve(fixture(shell.Version, body), body)
	request(t, s, `{"action":"check"}`, 200)
	if st := settled(t, s); st.Latest != shell.Version {
		t.Fatal(st)
	}
	install := fmt.Sprintf(`{"action":"install","version":%q}`, shell.Version)
	request(t, s, install, 200)
	st := settled(t, s)
	if v, err := bundleVersion(t.Context(), target); err != nil || v != old || !strings.Contains(st.Error, "safely stop") || len(restarted) != 0 {
		t.Fatalf("rollback: %s %v %+v", v, err, st)
	}
	t.Log("Busy workspace: restored previous bundle without restart")
	busy = false
	request(t, s, install, 200)
	select {
	case <-restarted:
	case <-time.After(15 * time.Second):
		t.Fatal(settled(t, s))
	}
	if v, err := bundleVersion(t.Context(), target); err != nil || v != shell.Version {
		t.Fatal(v, err)
	}
	out, err := exec.Command(filepath.Join(target, executable), "--version").Output()
	if err != nil || strings.TrimSpace(string(out)) != shell.Title {
		t.Fatal(err, string(out))
	}
	t.Logf("Updated and requested relaunch: %s", out)
}
