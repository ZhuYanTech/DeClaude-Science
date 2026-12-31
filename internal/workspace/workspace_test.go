package workspace

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ZhuYanTech/DeClaude-Science/internal/shell"
)

func TestDesktopSession(t *testing.T) {
	if os.Getenv("DCS_SMOKE") != "1" {
		t.Skip("integration test on a Mac with the pinned source")
	}
	dir, err := os.MkdirTemp("/private/tmp", "dcs-flow-")
	if err != nil {
		t.Fatal(err)
	}
	t.Log(dir)
	work, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, err = work.Launch(t.Context(), http.NotFoundHandler(), shell.Language{}, func(stage, step string, pct int) { t.Log(stage, step, pct) })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	if err := work.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	next, err := New(dir)
	if err != nil || next.data("") != work.data("") {
		t.Fatal("data location changed on reopen", err)
	}
	t.Log("Data location", next.data(""))
	os.RemoveAll(dir)
}

func TestDataLocation(t *testing.T) {
	for _, old := range []bool{false, true} {
		root, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		want := filepath.Join(root, ".declaude-science")
		if old {
			want = filepath.Join(root, "Library", "Application Support", "DeClaude Science", "workspace", "home", ".claude-science")
			if err := os.MkdirAll(want, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(want, "operon-cli.db"), nil, 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(want, "encryption.key"), []byte("existing"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		for range 2 {
			w, err := New(root)
			if err != nil {
				t.Fatal(err)
			}
			if w.data("") != want || w.data("daemon.sock") != filepath.Join(want, "daemon.sock") {
				t.Fatal(w.data(""))
			}
			if st, err := os.Stat(want); err != nil || st.Mode().Perm() != 0700 {
				t.Fatal(st, err)
			}
			if old {
				if b, err := os.ReadFile(w.data("encryption.key")); err != nil || string(b) != "existing" {
					t.Fatal("lost existing key")
				}
				if _, err := os.Stat(filepath.Join(root, ".declaude-science")); !os.IsNotExist(err) {
					t.Fatal("created competing workspace")
				}
			}
		}
	}
}
