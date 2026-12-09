package main

import (
	"log"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/uihost"

	"gooffice/internal/core/appinfo"
	"gooffice/internal/core/store"
	"gooffice/internal/core/workspace"
	"gooffice/internal/ui/command"
	"gooffice/internal/ui/shell"
	"gooffice/internal/ui/theme"
	"gooffice/internal/ui/widget"
)

func main() {
	st, warnings := store.Open("")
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
				Appearance:  tango.Appearance{TitleBar: tango.TitleBarNone},
			},
			Flavor: shell.NewTangoTheme,
		}, s.Draw, ui.RunnerOptions{})
		if err != nil {
			log.Fatal(err)
		}
		s.BindWindow(app, surface)
		s.BindRunner(runner)
		configureStartupCapture(surface, runner)
		app.OnOpenFiles(func(paths []string) {
			runner.Post(func() { openStartupPaths(ws, s, paths) })
		})
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

func startupDefaultSize() (int, int) {
	return theme.WindowWidth, theme.WindowHeight
}
