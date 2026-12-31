package update

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ZhuYanTech/DeClaude-Science/internal/privatefile"
	"github.com/ZhuYanTech/DeClaude-Science/internal/shell"
)

type state struct {
	Auto   bool   `json:"auto"`
	Phase  string `json:"phase"`
	Latest string `json:"latest,omitempty"`
	Error  string `json:"error,omitempty"`
}

type Service struct {
	mu      sync.Mutex
	state   state
	ctx     context.Context
	file    string
	current string
	client  *http.Client
	stop    func(context.Context) error
	restart func()
	target  func() (string, error)
}

func New(ctx context.Context, home string, stop func(context.Context) error, restart func()) *Service {
	s := &Service{
		ctx: ctx, file: filepath.Join(home, "declaude-updates.json"),
		stop: stop, restart: restart, target: currentBundle, current: shell.Version,
		client: &http.Client{
			Timeout:       2 * time.Minute,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	b, err := privatefile.Read(s.file, 1024)
	if !errors.Is(err, os.ErrNotExist) && (err != nil || json.Unmarshal(b, &s.state.Auto) != nil) {
		s.state.Auto = false
		s.state.Error = "Automatic updates are off. Could not read the saved setting."
	}
	return s
}

func (s *Service) save(enabled bool) error {
	f, err := os.CreateTemp(filepath.Dir(s.file), ".updates-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(enabled)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), s.file)
}

// Startup runs before the workspace opens. A failed update is non-fatal.
func (s *Service) Startup(progress func(string)) bool {
	if !s.state.Auto {
		return false
	}
	progress("Checking for updates")
	return s.run("auto", "", progress)
}

func (s *Service) set(phase, version string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Phase, s.state.Latest, s.state.Error = phase, version, ""
	if err != nil {
		s.state.Error = err.Error()
	}
}

func (s *Service) run(action, expected string, progress func(string)) bool {
	r, err := latest(s.ctx, s.client)
	switch {
	case err != nil:
		s.set("", "", err)
	case !r.newer(s.current):
		s.set("current", "", nil)
	case action == "check" || action == "install" && r.Version != expected:
		s.set("available", r.Version, nil)
	default:
		if progress != nil {
			progress("Installing v" + r.Version)
		}
		target, err := s.target()
		if err == nil {
			err = r.install(s.ctx, s.client, target, s.current, s.stop)
		}
		if err != nil {
			s.set("available", r.Version, err)
			return false
		}
		s.set("restarting", r.Version, nil)
		s.restart()
		return true
	}
	return false
}

// The bridge may time out or the user may close About during the download.
// The application owns the one in-flight operation, and About can reattach.
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	var c struct {
		Action  string
		Enabled *bool
		Version string
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if r.Method != "POST" || decoder.Decode(&c) != nil || decoder.Decode(new(any)) != io.EOF {
		w.WriteHeader(400)
		io.WriteString(w, `{"detail":"Invalid update request."}`)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case c.Action == "status":
	case s.state.Phase == "checking" || s.state.Phase == "installing" || s.state.Phase == "restarting":
		// Repeated clicks return the running operation.
	case c.Action == "auto" && c.Enabled != nil:
		if s.save(*c.Enabled) != nil {
			w.WriteHeader(500)
			io.WriteString(w, `{"detail":"Could not save automatic updates."}`)
			return
		}
		s.state.Auto, s.state.Error = *c.Enabled, ""
	case c.Action == "check":
		s.state.Phase, s.state.Error, s.state.Latest = "checking", "", ""
		go s.run(c.Action, "", nil)
	case c.Action == "install" && s.state.Phase == "available" && s.state.Latest == c.Version:
		s.state.Phase, s.state.Error = "installing", ""
		go s.run(c.Action, c.Version, nil)
	default:
		w.WriteHeader(400)
		io.WriteString(w, `{"detail":"Check for updates before installing."}`)
		return
	}
	json.NewEncoder(w).Encode(s.state)
}
