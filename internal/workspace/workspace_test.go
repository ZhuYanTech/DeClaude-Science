package workspace

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"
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
	_, err = work.Launch(t.Context(), http.NotFoundHandler(), func(step string) { t.Log(step) })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	if err := work.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(dir)
}
