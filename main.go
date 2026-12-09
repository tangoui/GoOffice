package main

import (
	"context"
	"log"
	"os"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/uihost"

	"gooffice/internal/core/appinfo"
	"gooffice/internal/core/i18n"
	"gooffice/internal/core/pdf/cacheworker"
	"gooffice/internal/core/policy"
	"gooffice/internal/core/store"
	"gooffice/internal/core/update"
	"gooffice/internal/core/workspace"
	"gooffice/internal/ui/command"
	"gooffice/internal/ui/shell"
	"gooffice/internal/ui/theme"
	"gooffice/internal/ui/widget"
)

var startupFirstPresent func(uihost.FirstPresent)
var startupSurfaceKind tango.SurfaceKind

func main() {
	if len(os.Args) == 3 && os.Args[1] == cacheworker.Argument {
		if err := cacheworker.Run(os.Args[2]); err != nil {
			log.Fatal(err)
		}
		return
	}
	rules, policyErr := policy.Load()
	st, warnings := store.OpenWithPolicy("", rules)
	if policyErr != nil {
		warnings = append(warnings, policyErr)
	}
	i18n.SetLocale(st.Settings().Locale)
	for _, warning := range warnings {
		log.Print(warning)
		widget.Toast(warning.Error())
	}
	reg := command.New()
	ws := workspace.New()
	s := shell.New(reg, ws, st)
	shell.RegisterCommands(reg, s)
	defer s.ClosePDFs()
	width, height := startupSize()
	quitOnClose := true
	app := tango.New(tango.Options{Name: appinfo.Name, ID: appinfo.ID, QuitOnLastClose: &quitOnClose})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.BindPDFCacheWorker(func(dir string) error { return cacheworker.Start(ctx, dir) })
	var openFiles func([]string)
	var launchFiles []string
	app.OnOpenFiles(func(paths []string) {
		if openFiles == nil {
			launchFiles = append(launchFiles, paths...)
			return
		}
		openFiles(paths)
	})
	app.OnReady(func() {
		runner, surface, err := uihost.Open(app, uihost.Options{
			Surface: tango.SurfaceOptions{
				Title:       appinfo.Name,
				Width:       width,
				Height:      height,
				MinWidth:    theme.MinWindowWidth,
				MinHeight:   theme.MinWindowHeight,
				Resizable:   true,
				Centered:    true,
				AcceptFiles: true,
				Kind:        startupSurfaceKind,
				Appearance:  tango.Appearance{TitleBar: tango.TitleBarNone},
			},
			Flavor:         shell.NewTangoTheme,
			OnFirstPresent: startupFirstPresent,
		}, s.Draw, ui.RunnerOptions{})
		if err != nil {
			log.Fatal(err)
		}
		s.BindWindow(app, surface)
		s.BindRunner(runner)
		s.StartUpdates(ctx, app, runner, update.ManifestURL, update.PublicKey)
		configureStartupCapture(surface, runner)
		openFiles = func(paths []string) {
			runner.Post(func() { openStartupPaths(ws, s, paths) })
		}
		if len(launchFiles) != 0 {
			openFiles(launchFiles)
			launchFiles = nil
		}
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

func startupDefaultSize() (int, int) {
	return theme.WindowWidth, theme.WindowHeight
}
