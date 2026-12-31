// Package update installs only DeClaude Science in the user's Applications
// directory (npm launcher) or at the running bundle's path (in-app update).
package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ZhuYanTech/CS-Manager/declaude-science/internal/shell"
	"github.com/ZhuYanTech/CS-Manager/internal/versions"
	"golang.org/x/sys/unix"
)

const bundle = shell.Product + ".app"
const executable = "Contents/MacOS/" + shell.Product

func currentBundle() (string, error) {
	exe, err := os.Executable()
	app := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if err != nil || filepath.Base(app) != bundle || filepath.Join(app, executable) != exe {
		return "", errors.New("Please run DeClaude Science from its application bundle.")
	}
	return app, nil
}

func bundleVersion(ctx context.Context, app string) (string, error) {
	invalid := errors.New("The application identity or signature is invalid.")
	if info, err := os.Lstat(app); err != nil || !info.IsDir() {
		return "", invalid
	}
	if err := exec.CommandContext(ctx, "/usr/bin/codesign", "--verify", "--deep", "--strict", app).Run(); err != nil {
		return "", invalid
	}
	value := func(key string) string {
		out, err := exec.CommandContext(ctx, "/usr/bin/plutil", "-extract", key, "raw", filepath.Join(app, "Contents/Info.plist")).Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	version := value("CFBundleShortVersionString")
	if value("CFBundleIdentifier") != "local.declaude.science" || value("CFBundleExecutable") != shell.Product || !stable.MatchString(version) {
		return "", invalid
	}
	return version, nil
}

// Install is also used by an older npm launcher after the app updated itself.
// A newer installation must survive subsequent launches from that package.
func Install(ctx context.Context) error {
	src, err := currentBundle()
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return errors.New("Could not locate the home directory.")
	}
	parent := filepath.Join(home, "Applications")
	if err := os.MkdirAll(parent, 0755); err != nil {
		return err
	}
	target := filepath.Join(parent, bundle)
	var old string
	if _, err := os.Lstat(target); err == nil {
		old, err = bundleVersion(ctx, target)
		if err != nil {
			return err
		}
		if cmp, _ := versions.Compare(old, shell.Version); cmp >= 0 {
			return nil
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	root, err := os.MkdirTemp(parent, ".declaude-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	stage := filepath.Join(root, bundle)
	if err := exec.CommandContext(ctx, "/usr/bin/ditto", src, stage).Run(); err != nil {
		return fmt.Errorf("could not copy the application: %w", err)
	}
	return commit(ctx, stage, target, old, shell.Version, nil)
}

// The stage is on the destination volume. Never remove the running app
// before validating the replacement, or discard an unrelated bundle.
func commit(ctx context.Context, stage, target, old, next string, stop func(context.Context) error) error {
	if v, err := bundleVersion(ctx, stage); err != nil || v != next {
		return errors.New("The new application failed verification.")
	}
	out, err := exec.CommandContext(ctx, filepath.Join(stage, executable), "--version").Output()
	if err != nil || strings.TrimSpace(string(out)) != shell.Product+" v"+next {
		return errors.New("The new application could not run or reported the wrong version.")
	}
	if old == "" {
		return unix.RenamexNp(stage, target, unix.RENAME_EXCL)
	}
	if v, err := bundleVersion(ctx, target); err != nil || v != old {
		return errors.New("The installed application changed. Check again.")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := unix.RenamexNp(stage, target, unix.RENAME_SWAP); err != nil {
		return errors.New("Could not replace the app. Check write permissions.")
	}
	if stop != nil && stop(ctx) != nil {
		if err := unix.RenamexNp(stage, target, unix.RENAME_SWAP); err != nil {
			return errors.New("The update was installed. Quit and reopen after saving your work.")
		}
		return errors.New("The workspace could not safely stop. Finish active tasks and retry.")
	}
	return nil
}
