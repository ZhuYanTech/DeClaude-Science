package shell

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRuntimeFailure(t *testing.T) {
	for _, name := range []string{"redirect", "not found", "invalid gzip", "unexpected path", "missing part", "wrong version", "duplicate"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/cs-runtime-0.1.76-darwin-arm64.1.tgz" || r.Header.Get("Authorization") != "" {
					t.Errorf("unexpected download %s", r.URL.Path)
				}
				switch name {
				case "redirect":
					http.Redirect(w, r, "/other", 302)
					return
				case "not found":
					http.NotFound(w, r)
					return
				case "invalid gzip":
					io.WriteString(w, "bad")
					return
				}
				gz := gzip.NewWriter(w)
				defer gz.Close()
				tr := tar.NewWriter(gz)
				defer tr.Close()
				add := func(path, body string) {
					tr.WriteHeader(&tar.Header{Name: path, Size: int64(len(body)), Mode: 0600})
					io.WriteString(tr, body)
				}
				pkg := `{"name":"@zhuyan-tech/cs-runtime","version":"0.1.76-darwin-arm64.1"}`
				if name == "wrong version" {
					pkg = strings.Replace(pkg, "76", "77", 1)
				}
				add("package/package.json", pkg)
				if name == "unexpected path" {
					add("../bad", "x")
				}
				if name == "duplicate" {
					add("package/package.json", pkg)
				}
			}))
			defer server.Close()
			_, err := runtimeSource(t.Context(), dir, filepath.Join(dir, "absent"), server.URL+"/cs-runtime-", func(string, string, int) {})
			if err == nil {
				t.Fatal("invalid package accepted")
			}
			if entries, e := os.ReadDir(dir); e != nil || len(entries) != 0 {
				t.Fatal("incomplete download left on disk", entries, e)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := runtimeSource(ctx, t.TempDir(), "missing", runtimeURL, func(string, string, int) {}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestNPMRuntime(t *testing.T) {
	if os.Getenv("DCS_NPM_SMOKE") != "1" {
		t.Skip("downloads the pinned macOS runtime from npm")
	}
	home := t.TempDir()
	last := -1
	raw, err := runtimeSource(t.Context(), home, filepath.Join(home, "missing"), runtimeURL, func(stage, detail string, pct int) {
		if strings.Contains(detail, "Downloading") {
			if pct <= last || pct > 100 {
				t.Errorf("unexpected progress: %d after %d", pct, last)
			}
			last = pct
			if pct%25 == 0 {
				t.Log(detail)
			}
		}
	})
	if err != nil || last != 100 || !verified(raw) {
		t.Fatal(err, last)
	}
	cached, err := runtimeSource(t.Context(), home, "missing", "invalid:", func(string, string, int) {})
	if err != nil || !bytes.Equal(raw, cached) {
		t.Fatal("offline cache", err)
	}
	if err := adaptEntry(raw); err != nil {
		t.Fatal(err)
	}
	if _, err := webFiles(raw, Language{Preference: "system", System: "en"}); err != nil {
		t.Fatal(err)
	}
	t.Log("Verified npm archive, pinned CLI, offline reuse and workspace resources")
}
