// Package workspace owns a single, private, loopback-only workbench process.
package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ZhuYanTech/DeClaude-Science/internal/shell"
)

type Workspace struct {
	Home    string
	dataDir string
	root    string
	child   *exec.Cmd
	exited  chan struct{}
	bridge  *http.Server
	origin  string
	stopMu  sync.Mutex
}

func Home(userHome string) string {
	return filepath.Join(userHome, "Library", "Application Support", shell.Product, "workspace", "home")
}

func New(userHome string) (*Workspace, error) {
	home := Home(userHome)
	root := filepath.Dir(home)
	support := filepath.Dir(root)
	// Keep existing projects and their encryption key together on upgrade.
	// Never move a running database, or create a competing empty one.
	data := filepath.Join(userHome, ".declaude-science")
	legacy := filepath.Join(home, ".claude-science")
	if _, err := os.Lstat(filepath.Join(legacy, "operon-cli.db")); err == nil {
		data = legacy
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	for _, dir := range []string{support, root, home, data, filepath.Join(home, "tmp")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
		resolved, err := filepath.EvalSymlinks(dir)
		info, e := os.Lstat(dir)
		if err != nil || resolved != dir || e != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
			return nil, errors.New("The workspace requires a private directory owned by the current user.")
		}
	}
	return &Workspace{Home: home, dataDir: data, exited: make(chan struct{})}, nil
}

func (w *Workspace) data(name string) string { return filepath.Join(w.dataDir, name) }

func (w *Workspace) Launch(ctx context.Context, handler http.Handler, language shell.Language, report shell.Report) (string, error) {
	if len(w.data("daemon.sock")) >= 104 {
		return "", errors.New("The workspace path exceeds the macOS socket path limit.")
	}
	if conn, err := net.DialTimeout("unix", w.data("daemon.sock"), time.Second); err == nil {
		conn.Close()
		return "", errors.New("This workspace is in use. Quit the previous instance of DeClaude Science first.")
	}
	dir, err := os.MkdirTemp(filepath.Dir(filepath.Dir(w.Home)), "run-")
	if err != nil {
		return "", err
	}
	w.root = dir
	ok := false
	defer func() {
		if !ok {
			if w.child != nil && w.child.Process != nil {
				_ = w.child.Process.Signal(syscall.SIGTERM)
				select {
				case <-w.exited:
				case <-time.After(10 * time.Second):
					return
				}
			}
			w.cleanup()
		}
	}()
	if err := shell.Build(ctx, dir, w.Home, language, report); err != nil {
		return "", err
	}
	bin := filepath.Join(dir, "claude-science")
	report("runtime", "Verifying local components…", 0)
	for _, args := range [][]string{{"--force", "--sign", "-", "--identifier", "local.declaude.science.runtime", bin}, {"--verify", "--strict", bin}} {
		if err := exec.CommandContext(ctx, "/usr/bin/codesign", args...).Run(); err != nil {
			return "", fmt.Errorf("Could not sign workspace components: %w", err)
		}
	}
	socket := filepath.Join(dir, "api")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		return "", err
	}
	if err := os.Chmod(socket, 0600); err != nil {
		listener.Close()
		return "", err
	}
	w.bridge = &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: time.Minute}
	go w.bridge.Serve(listener)
	log, err := os.CreateTemp(w.Home, ".startup-*.log")
	if err != nil {
		return "", err
	}
	defer log.Close()
	report("workspace", "Starting the local service…", 0)
	// Use the real account home for the native sandbox's protected-home rules.
	// All app state and sessions live in the dedicated --data-dir.
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	cmd := exec.Command(bin, "serve", "--no-browser", "--host", "127.0.0.1", "--port", "0", "--sandbox-port", "0", "--no-auto-update", "--data-dir", w.data(""))
	cmd.Dir = w.Home
	cmd.Env = []string{
		"HOME=" + home, "DCS_HOME=" + w.Home, "DCS_SOCKET=" + socket,
		"TMPDIR=" + filepath.Join(w.Home, "tmp"), "LANG=en_US.UTF-8",
		"XDG_CONFIG_HOME=" + filepath.Join(w.Home, "config"),
		"XDG_CACHE_HOME=" + filepath.Join(w.Home, "cache"),
		"XDG_DATA_HOME=" + filepath.Join(w.Home, "share"),
		"PATH=/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin",
		"OPERON_DISABLE_TELEMETRY=1", "OPERON_DISABLE_NONESSENTIAL_TRAFFIC=1",
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Stderr = log
	if err := cmd.Start(); err != nil {
		return "", err
	}
	w.child = cmd
	go func() { cmd.Wait(); close(w.exited) }()
	report("workspace", "Opening your data…\nThis can take a few minutes.", 0)
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	ticker := time.NewTicker(120 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-w.exited:
			return "", fmt.Errorf("Workspace startup failed. Check %s", log.Name())
		case <-ctx.Done():
			return "", fmt.Errorf("Workspace startup timed out. Check %s", log.Name())
		case <-ticker.C:
			var lock struct {
				PID, Port    int
				RequireToken bool `json:"require_token"`
				Sock         string
			}
			b, err := os.ReadFile(w.data("operon.lock"))
			if err != nil || json.Unmarshal(b, &lock) != nil || lock.PID != cmd.Process.Pid || !lock.RequireToken || lock.Sock != w.data("daemon.sock") || lock.Port <= 0 {
				continue
			}
			w.origin = "http://127.0.0.1:" + strconv.Itoa(lock.Port)
			if _, err := w.status(ctx); err != nil {
				continue
			}
			link, err := w.Link(ctx)
			if err != nil {
				continue
			}
			ok = true
			os.Remove(log.Name())
			report("workspace", "Connecting to workspace…", 0)
			return link, nil
		}
	}
}

func (w *Workspace) cleanup() {
	if w.bridge != nil {
		w.bridge.Close()
	}
	if w.root != "" {
		os.RemoveAll(w.root)
	}
}

func (w *Workspace) Link(ctx context.Context) (string, error) {
	sock := w.data("daemon.sock")
	info, err := os.Lstat(sock)
	if err != nil || info.Mode()&os.ModeSocket == 0 || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
		return "", errors.New("The workspace session socket is unavailable.")
	}
	client := local()
	client.Transport = &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", sock)
	}}
	defer client.CloseIdleConnections()
	req, _ := http.NewRequestWithContext(ctx, "POST", "http://localhost/nonce", nil)
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var n struct {
		Nonce string
		Port  int
		Host  string `json:"url_host"`
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 16384)).Decode(&n) != nil || n.Nonce == "" || w.origin != "http://127.0.0.1:"+strconv.Itoa(n.Port) {
		return "", errors.New("The workspace session did not match.")
	}
	if n.Host == "" {
		n.Host = "localhost"
	}
	if n.Host != "localhost" && n.Host != "127.0.0.1" {
		return "", errors.New("The workspace address is not local.")
	}
	return "http://" + net.JoinHostPort(n.Host, strconv.Itoa(n.Port)) + "/?nonce=" + url.QueryEscape(n.Nonce), nil
}

func local() *http.Client {
	return &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (w *Workspace) status(ctx context.Context) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", w.origin+"/daemon/status", nil)
	if err != nil {
		return false, err
	}
	resp, err := local().Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	var st struct {
		PID           int
		Boot          string
		Data          string `json:"data_dir"`
		Frames        *int   `json:"active_frames"`
		Conversations *int   `json:"active_conversations"`
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&st) != nil || st.PID != w.child.Process.Pid || st.Boot != "serving" || st.Data != w.data("") || st.Frames == nil || st.Conversations == nil {
		return false, errors.New("Unexpected workspace service identity or status.")
	}
	return *st.Frames == 0 && *st.Conversations == 0, nil
}

func (w *Workspace) Stop(ctx context.Context) error {
	w.stopMu.Lock()
	defer w.stopMu.Unlock()
	if w.child == nil {
		return nil
	}
	select {
	case <-w.exited:
		w.cleanup()
		return nil
	default:
	}
	idle, err := w.status(ctx)
	if err != nil {
		return err
	}
	if !idle {
		return errors.New("Workspace tasks are still running.")
	}
	link, err := w.Link(ctx)
	if err != nil {
		return err
	}
	u, _ := url.Parse(link)
	client := local()
	client.Jar, _ = cookiejar.New(nil)
	origin := u.Scheme + "://" + u.Host
	form := url.Values{"nonce": {u.Query().Get("nonce")}, "dest": {"/"}}
	for _, step := range []struct{ method, path, body string }{{"POST", "/api/auth/nonce", form.Encode()}, {"GET", "/", ""}, {"POST", "/daemon/shutdown", ""}} {
		req, _ := http.NewRequestWithContext(ctx, step.method, origin+step.path, strings.NewReader(step.body))
		req.Header.Set("Origin", origin)
		if step.body != "" {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Accept", "text/html")
		}
		for _, cookie := range client.Jar.Cookies(req.URL) {
			if cookie.Name == "operon_csrf" {
				req.Header.Set("X-Operon-Csrf", cookie.Value)
			}
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		resp.Body.Close()
		if resp.StatusCode != 200 && !(step.body != "" && (resp.StatusCode == 303 || resp.StatusCode == 302)) {
			return fmt.Errorf("The workspace could not shut down safely (%s %d)", step.path, resp.StatusCode)
		}
	}
	select {
	case <-w.exited:
		w.cleanup()
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
