package app

import (
	"embed"
	"sync"

	"foundation/internal/shelf"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// Run exposes only the package service to the embedded frontend.
func Run(assets embed.FS, icon []byte) error {
	var app *application.App
	var window *application.WebviewWindow
	var deferredQuit sync.Once
	shouldQuit := func() bool {
		done := shelf.Drain()
		select {
		case <-done:
			return true
		default:
			deferredQuit.Do(func() {
				go func() {
					window.Hide()
					<-done
					app.Quit()
				}()
			})
			return false
		}
	}
	app = application.New(application.Options{
		Name: "ToolShelf", Description: "本机开发工具与版本管理", Icon: icon,
		Services:   []application.Service{application.NewService(&shelf.Service{})},
		Assets:     application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Mac:        application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		ShouldQuit: shouldQuit,
		OnShutdown: func() { <-shelf.Drain() },
	})
	window = app.Window.NewWithOptions(windowOptions())
	shelf.SetAdoptionPicker(func() (string, error) {
		return app.Dialog.OpenFile().AttachToWindow(window).PromptForSingleSelection()
	})
	shelf.SetStoragePicker(func() (string, error) {
		return app.Dialog.OpenFile().CanChooseFiles(false).CanChooseDirectories(true).CanCreateDirectories(true).AttachToWindow(window).PromptForSingleSelection()
	})
	shelf.OnAppUpdated(func() { go func() { <-shelf.Drain(); app.Quit() }() })
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if !shouldQuit() {
			event.Cancel()
		}
	})
	return app.Run()
}
