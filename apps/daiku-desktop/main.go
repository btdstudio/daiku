// Command daiku-desktop is the Wails desktop app.
package main

import (
	"embed"
	"fmt"
	"io/fs"
	"os"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/app"
	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/sidecar"
	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/viewstate"
	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:dist
var dist embed.FS

//go:embed src/theme/themes/themes.json
var themes []byte

// devURL is the Vite dev server URL, honoured in non-production builds only.
func devURL(getenv func(string) string, production bool) string {
	if production {
		return ""
	}
	return getenv("DAIKU_APP_DEV_URL")
}

// storeFor picks the view-state store and the config dir. A measure build, or a
// failed dir lookup, gets an isolated store and no dir, so a run neither reads
// nor writes the config dir (R2) and settings fall back to defaults.
func storeFor(measuring bool, dir string, err error) (*viewstate.Store, string) {
	if measuring || err != nil {
		return viewstate.Isolated(), ""
	}
	return viewstate.Load(dir), dir
}

func main() {
	assets, err := fs.Sub(dist, "dist")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	// Wails' asset server proxies to FRONTEND_DEVSERVER_URL, so the origin and
	// /wails/* stay the same as in a built app. No CSP header in dev: Vite's
	// React preamble is an inline script.
	dev := devURL(os.Getenv, production) != ""
	if dev {
		os.Setenv("FRONTEND_DEVSERVER_URL", devURL(os.Getenv, production))
	}

	// Loading reads the saved file only: no probe, no write (R11).
	viewDir, viewErr := viewstate.Dir()
	store, dir := storeFor(app.Measuring, viewDir, viewErr)
	desktop := app.NewDesktop(sidecar.Resolve(), store)
	app.SetConfig(desktop, app.Config{Themes: themes, Dir: dir})
	origins := app.Origins(devURL(os.Getenv, production))
	lc := app.NewLifecycle(desktop, store)

	a := application.New(application.Options{
		Name: "daiku",
		Services: []application.Service{
			application.NewService(desktop),
		},
		ShouldQuit: lc.BeginQuit,
		OnShutdown: lc.Shutdown,
		Mac: application.MacOptions{
			// A measure run ends by closing its window.
			ApplicationShouldTerminateAfterLastWindowClosed: app.Measuring,
		},
		Assets: application.AssetOptions{
			Handler: application.BundledAssetFileServer(assets),
			Middleware: application.ChainMiddleware(
				app.OriginMiddleware(origins),
				app.CSPMiddleware(!dev),
				checkMiddleware(),
			),
		},
	})
	a.HandleStream("terminal", app.TerminalStream(desktop))
	app.SetEmitter(desktop, a.Event.Emit)
	app.StartMeasure(desktop)
	app.WatchSettings(desktop)
	a.Menu.Set(app.Menu(a))
	win := a.Window.NewWithOptions(app.WindowOptions(store.Current().Window))
	app.Install(a, win, lc, store, origins)
	app.SetShell(desktop, app.NewShell(a))
	installCheck(a, win)

	os.Exit(checkExit(a.Run()))
}
