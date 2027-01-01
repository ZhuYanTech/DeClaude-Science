//go:build darwin && arm64

package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ZhuYanTech/DeClaude-Science/internal/models"
	"github.com/ZhuYanTech/DeClaude-Science/internal/shell"
	"github.com/ZhuYanTech/DeClaude-Science/internal/update"
	"github.com/ZhuYanTech/DeClaude-Science/internal/workspace"
	"github.com/egoist/mygo"
)

func userHome() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return "", errors.New("Could not locate the home directory.")
	}
	return home, nil
}

func start(ctx context.Context, home string, language shell.Language, report shell.Report) (string, func(), error) {
	report("workspace", "Initializing workspace…", 0)
	work, err := workspace.New(home)
	if err != nil {
		return "", nil, err
	}
	updates := update.New(ctx, work.Home, work.Stop, func() { mygo.App.Relaunch() })
	if updates.Startup(func(message string) { report("workspace", message, 0) }) {
		return "", nil, nil
	}
	report("models", "Loading saved models…", 0)
	library, err := models.Open(work.Home)
	if err != nil {
		return "", nil, err
	}
	// Optional sources report to Settings only, outside the startup sequence.
	library.StartDiscovery(ctx)
	mux := http.NewServeMux()
	mux.Handle("POST /updates", updates)
	mux.Handle("POST /language", language)
	mux.Handle("/", library.Handler())
	link, err := work.Launch(ctx, mux, language, report)
	if err != nil {
		return "", nil, err
	}
	return link, func() {
		shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := work.Stop(shutdown); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}, nil
}

// Keep notices inside the executable. Older updaters reject new archive paths.
//
//go:embed LICENSE
var license string

//go:embed THIRD_PARTY_NOTICES.txt
var thirdPartyNotices string

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--licenses" {
		fmt.Println(license)
		fmt.Print(thirdPartyNotices)
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(shell.Title)
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--install" {
		if err := update.Install(context.Background()); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	home, err := userHome()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	mygo.App.SetName(shell.Product)
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan func(), 1)
	mygo.App.WhenReady(func() {
		language := shell.ReadLanguage(workspace.Home(home), mygo.App.PreferredLanguages())
		win := mygo.NewWindow(mygo.WindowOptions{Title: shell.Title, Width: 1180, Height: 820,
			Page: mygo.PageOptions{Untrusted: true, Session: mygo.NewEphemeralSession()}})
		// Use the signed bundle's own icon for the native macOS title bar.
		if exe, err := os.Executable(); err == nil {
			contents := filepath.Dir(filepath.Dir(exe))
			if filepath.Base(contents) == "Contents" && filepath.Ext(filepath.Dir(contents)) == ".app" {
				win.SetRepresentedFile(filepath.Dir(contents))
			}
		}
		page := win.Page()
		page.OnPageTitleUpdated(func(e *mygo.TitleEvent) { e.PreventDefault() })
		showError := func(err error) {
			if ctx.Err() != nil {
				return
			}
			mygo.Dialog.Message(mygo.MessageOptions{Parent: win, Message: language.Text("Could not open " + shell.Product), Detail: language.Text(err.Error())})
			mygo.App.Quit()
		}
		page.OnDidFailLoad(func(*mygo.LoadError) {
			go showError(errors.New("The workspace page failed to load. Reopen the app to retry."))
		})
		ready := make(chan struct{})
		var once sync.Once
		page.OnDOMReady(func() { once.Do(func() { close(ready) }) })
		page.LoadHTML(language.StartupHTML(), "")
		go func() {
			select {
			case <-ctx.Done():
				done <- nil
				return
			case <-ready:
			}
			link, stop, err := start(ctx, home, language, func(stage, message string, percent int) {
				values, _ := json.Marshal([]any{stage, language.Progress(message), percent})
				_, _ = page.EvalContext(ctx, "window.dcsLaunch?.update(..."+string(values)+")")
			})
			done <- stop
			if ctx.Err() != nil || (link == "" && err == nil) {
				return
			}
			if err != nil {
				showError(err)
				return
			}
			if page.LoadURL(link) != nil {
				showError(errors.New("Could not load the local workspace."))
			}
		}()
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { cancel() })
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	cancel()
	if stop := <-done; stop != nil {
		stop()
	}
}
