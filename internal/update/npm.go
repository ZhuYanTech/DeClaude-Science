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
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	packageName = "@zhuyan-tech/declaude-science"
	registry    = "https://registry.npmjs.org/"
	latestURL   = registry + "@zhuyan-tech%2fdeclaude-science/latest"
	maxArchive  = 64 << 20
)

var stable = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)
var invalidPackage = errors.New("The npm package failed verification. Please check again.")
var unavailable = errors.New("Could not reach npm. Check your connection and try again.")

type release struct {
	Name, Version string
	Dist          struct{ Tarball, Integrity string }
}

func fetch(ctx context.Context, client *http.Client, url string, limit int64) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, invalidPackage
	}
	resp, err := client.Do(request)
	if err != nil {
		return nil, unavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound && url == latestURL {
		return nil, errors.New("No public npm release is available yet.")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, unavailable
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, invalidPackage
	}
	return data, nil
}

// Only the fixed npm origin can supply metadata or archives. Neither the
// workspace nor a saved preference can supply an arbitrary URL or command.
func latest(ctx context.Context, client *http.Client) (release, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	var r release
	body, err := fetch(ctx, client, latestURL, 1<<20)
	if err != nil {
		return r, err
	}
	if json.Unmarshal(body, &r) != nil || r.Name != packageName || !stable.MatchString(r.Version) ||
		r.Dist.Tarball != registry+packageName+"/-/declaude-science-"+r.Version+".tgz" || !strings.HasPrefix(r.Dist.Integrity, "sha512-") {
		return release{}, invalidPackage
	}
	sum, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(r.Dist.Integrity, "sha512-"))
	if err != nil || len(sum) != sha512.Size {
		return release{}, invalidPackage
	}
	return r, nil
}

func (r release) newer(current string) bool {
	return newerVersion(r.Version, current)
}

func newerVersion(candidate, installed string) bool {
	if !stable.MatchString(candidate) || !stable.MatchString(installed) {
		return false
	}
	left, right := strings.Split(candidate, "."), strings.Split(installed, ".")
	for i, part := range left {
		a, _ := strconv.Atoi(part)
		b, _ := strconv.Atoi(right[i])
		if a != b {
			return a > b
		}
	}
	return false
}

func (r release) install(ctx context.Context, client *http.Client, target, current string, stop func(context.Context) error) error {
	if !r.newer(current) {
		return invalidPackage
	}
	body, err := fetch(ctx, client, r.Dist.Tarball, maxArchive)
	if err != nil {
		return err
	}
	sum := sha512.Sum512(body)
	if r.Dist.Integrity != "sha512-"+base64.StdEncoding.EncodeToString(sum[:]) {
		return invalidPackage
	}
	root, err := os.MkdirTemp(filepath.Dir(target), ".declaude-")
	if err != nil {
		return errors.New("Move the app to a writable Applications folder and try again.")
	}
	defer os.RemoveAll(root)
	stage := filepath.Join(root, bundle)
	if err := unpack(body, stage, r.Version); err != nil {
		return invalidPackage
	}
	return commit(ctx, stage, target, current, r.Version, stop)
}

// Extract only the known signed bundle. Never run npm scripts or restore
// links, owner information or modes from the tarball.
func unpack(body []byte, stage, version string) error {
	gz, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer gz.Close()
	reader := tar.NewReader(io.LimitReader(gz, 128<<20))
	manifest := false
	const prefix = "package/" + bundle + "/"
	for {
		h, err := reader.Next()
		if err == io.EOF && manifest {
			return nil
		}
		if err != nil || h.Typeflag != tar.TypeReg {
			return invalidPackage
		}
		switch h.Name {
		case "package/package.json":
			var pkg struct{ Name, Version string }
			data, err := io.ReadAll(io.LimitReader(reader, 65537))
			if err != nil || len(data) > 65536 || manifest || json.Unmarshal(data, &pkg) != nil || pkg.Name != packageName || pkg.Version != version {
				return invalidPackage
			}
			manifest = true
			continue
		case "package/README.md", "package/bin/declaude-science.cjs":
			continue
		}
		name, ok := strings.CutPrefix(h.Name, prefix)
		if !ok {
			return invalidPackage
		}
		mode := os.FileMode(0644)
		switch name {
		case executable:
			mode = 0755
		case "Contents/Info.plist", "Contents/Resources/Assets.car", "Contents/Resources/DeClaude.icns", "Contents/_CodeSignature/CodeResources":
		default:
			return invalidPackage
		}
		path := filepath.Join(stage, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, reader)
		if closeErr := f.Close(); err != nil || closeErr != nil {
			return invalidPackage
		}
	}
}
