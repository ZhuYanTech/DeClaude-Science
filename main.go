//go:build darwin && arm64

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/ZhuYanTech/DeClaude-Science/internal/models"
	"github.com/ZhuYanTech/DeClaude-Science/internal/shell"
	"github.com/ZhuYanTech/DeClaude-Science/internal/update"
	"github.com/ZhuYanTech/DeClaude-Science/internal/workspace"
	"github.com/egoist/mygo"
)

func appSupport() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return "", errors.New("无法确定用户主目录")
	}
	return filepath.Join(home, "Library", "Application Support", shell.Product), nil
}

func start(ctx context.Context, support string, progress func(string)) (string, func(), error) {
	work, err := workspace.New(support)
	if err != nil {
		return "", nil, err
	}
	updates := update.New(ctx, work.Home, work.Stop, func() { mygo.App.Relaunch() })
	if updates.Startup(progress) {
		return "", nil, nil
	}
	library, err := models.Open(work.Home)
	if err != nil {
		return "", nil, err
	}
	library.StartDiscovery(ctx)
	mux := http.NewServeMux()
	mux.Handle("POST /updates", updates)
	mux.Handle("/", library.Handler())
	link, err := work.Launch(ctx, mux, progress)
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

func main() {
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
	support, err := appSupport()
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
			mygo.Dialog.Message(mygo.MessageOptions{Parent: win, Message: "无法打开 " + shell.Product, Detail: err.Error()})
			mygo.App.Quit()
		}
		page.OnDidFailLoad(func(*mygo.LoadError) { go showError(errors.New("工作区页面加载失败，请重新打开应用")) })
		go func() {
			link, stop, err := start(ctx, support, func(step string) {
				if ctx.Err() == nil {
					win.SetTitle(shell.Title + " · " + step)
				}
			})
			done <- stop
			if ctx.Err() != nil || (link == "" && err == nil) {
				return
			}
			if err != nil {
				showError(err)
				return
			}
			win.SetTitle(shell.Title)
			if page.LoadURL(link) != nil {
				showError(errors.New("无法加载本地工作区"))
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
