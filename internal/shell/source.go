package shell

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/ZhuYanTech/DeClaude-Science/internal/privatefile"
)

// The two fixed npm tarballs contain five consecutive pieces of the original
// 0.1.76 (806773b6) macOS ZIP. The registry cannot select a different build.
const (
	runtimePackage = "@zhuyan-tech/cs-runtime"
	runtimeURL     = "https://registry.npmjs.org/" + runtimePackage + "/-/cs-runtime-"
	partSize       = 48 << 20
	archiveSize    = 207663498
	archiveHash    = "c264e5fd446bd4783864f5041c5218914d5fee18d683f87098839ed614b480eb"
	cliPath        = "Claude Science.app/Contents/Resources/bin/claude-science"
	cliSize        = 148890912
)

var invalidRuntime = errors.New("Claude Science 0.1.76 failed verification. Nothing was installed.")

// Report advances the current startup step. A newline separates an optional
// detail from the label. Only downloads report byte progress.
type Report func(stage, message string, percent int)

func verified(raw []byte) bool {
	return len(raw) == cliSize && fmt.Sprintf("%x", sha256.Sum256(raw)) == sourceHash
}

func readInstalled(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() != cliSize {
		return nil, invalidRuntime
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !verified(raw) {
		return nil, invalidRuntime
	}
	return raw, nil
}

func runtimeSource(ctx context.Context, home, installed, registry string, report Report) ([]byte, error) {
	report("runtime", "Checking Claude Science 0.1.76…", 0)
	if raw, err := readInstalled(installed); err == nil {
		return raw, nil
	}
	cache := filepath.Join(home, "claude-science-0.1.76-806773b6")
	if raw, err := privatefile.Read(cache, cliSize); err == nil && verified(raw) {
		return raw, nil
	}
	raw, err := downloadCLI(ctx, home, registry, report)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Only the original, verified CLI is cached. Build adapts an in-memory copy.
	f, err := os.CreateTemp(home, ".cli-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(raw)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}
	if err := os.Rename(f.Name(), cache); err != nil {
		return nil, err
	}
	return raw, nil
}

func downloadCLI(ctx context.Context, home, registry string, report Report) ([]byte, error) {
	tmp, err := os.CreateTemp(home, ".runtime-*.zip")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	client := &http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	progress := &downloadProgress{report: report, last: -1}
	progress.Write(nil)
	for i, span := range [][2]int{{0, 2}, {2, 5}} {
		version := fmt.Sprintf("0.1.76-darwin-arm64.%d", i+1)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, registry+version+".tgz", nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept-Encoding", "identity")
		res, err := client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, errors.New("Could not download Claude Science from npm. Check your connection and reopen the app.")
		}
		err = unpackVolume(res, version, span[0], span[1], tmp, progress)
		res.Body.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			return nil, err
		}
	}
	report("runtime", "Verifying the downloaded archive…", 0)
	return extractCLI(tmp)
}

type downloadProgress struct {
	report      Report
	total, last int
}

func (p *downloadProgress) Write(b []byte) (int, error) {
	p.total += len(b)
	if percent := p.total * 100 / archiveSize; percent != p.last {
		p.last = percent
		p.report("download", fmt.Sprintf("Downloading Claude Science from npm\n%.1f / %.1f MiB · %d%%", float64(p.total)/(1<<20), float64(archiveSize)/(1<<20), percent), percent)
	}
	return len(b), nil
}

func unpackVolume(res *http.Response, version string, start, end int, dst io.WriterAt, progress io.Writer) error {
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("npm returned HTTP %d. Reopen the app to retry the download.", res.StatusCode)
	}
	parts := make(map[string]int)
	limit := int64(1 << 20)
	for i := start; i < end; i++ {
		parts[fmt.Sprintf("package/%02d.part", i)] = i
		limit += int64(min(partSize, archiveSize-i*partSize))
	}
	if res.ContentLength > limit {
		return invalidRuntime
	}
	wire := &io.LimitedReader{R: res.Body, N: limit + 1}
	gz, err := gzip.NewReader(wire)
	if err != nil {
		return invalidRuntime
	}
	defer gz.Close()
	stream := &io.LimitedReader{R: gz, N: limit + 1}
	tr := tar.NewReader(stream)
	seen := map[string]bool{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil || h.Typeflag != tar.TypeReg || seen[h.Name] {
			return invalidRuntime
		}
		seen[h.Name] = true
		switch h.Name {
		case "package/package.json", "package/README.md":
			if h.Size > 64<<10 {
				return invalidRuntime
			}
			if h.Name == "package/package.json" {
				var pkg struct{ Name, Version string }
				body, err := io.ReadAll(tr)
				if err != nil || json.Unmarshal(body, &pkg) != nil || pkg.Name != runtimePackage || pkg.Version != version {
					return invalidRuntime
				}
			}
		default:
			i, ok := parts[h.Name]
			if !ok || h.Size != int64(min(partSize, archiveSize-i*partSize)) {
				return invalidRuntime
			}
			// Never create paths named by a tar entry. Order within a volume is irrelevant.
			out := io.NewOffsetWriter(dst, int64(i*partSize))
			if n, err := io.Copy(io.MultiWriter(out, progress), tr); err != nil || n != h.Size {
				return invalidRuntime
			}
			delete(parts, h.Name)
		}
	}
	if n, err := io.Copy(io.Discard, stream); err != nil || n != 0 || stream.N <= 0 || wire.N <= 0 || !seen["package/package.json"] || len(parts) > 0 {
		return invalidRuntime
	}
	return nil
}

func extractCLI(f *os.File) ([]byte, error) {
	hash := sha256.New()
	if n, err := io.Copy(hash, io.NewSectionReader(f, 0, archiveSize+1)); err != nil || n != archiveSize || fmt.Sprintf("%x", hash.Sum(nil)) != archiveHash {
		return nil, invalidRuntime
	}
	z, err := zip.NewReader(f, archiveSize)
	if err != nil {
		return nil, invalidRuntime
	}
	src, err := z.Open(cliPath)
	if err != nil {
		return nil, invalidRuntime
	}
	defer src.Close()
	raw := make([]byte, cliSize)
	if _, err = io.ReadFull(src, raw); err != nil || !verified(raw) {
		return nil, invalidRuntime
	}
	return raw, nil
}
