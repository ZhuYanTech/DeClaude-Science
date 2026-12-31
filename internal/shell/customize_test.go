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
	raw, err := ReadSource()
	if err != nil {
		t.Fatal(err)
	}
	if err := adaptEntry(raw); err != nil {
		t.Fatal(err)
	}
	files, err := webFiles(raw)
	if err != nil {
		t.Fatal(err)
	}
	scripts := map[string][]byte{"adapter": []byte(adapter + "\n" + routes), "entry": raw[entryStart:entryEnd]}
	for _, base := range []string{"assets/index-hy9frvzd", "assets/ProjectSettings-kkg1tokm", "assets/ControlPanelModal-eydnf6zm"} {
		if len(files[base+".js.br"]) > 0 || len(files[base+".js.gz"]) > 0 {
			t.Fatal(base)
		}
		scripts[base] = files[base+".js"]
	}
	if len(scripts) != 5 || !bytes.Contains(files["index.html"], []byte(Title)) {
		t.Fatal("missing scripts or title")
	}
	checkBrand(t, files, scripts["assets/index-hy9frvzd"])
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
