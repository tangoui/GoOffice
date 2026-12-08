package main

import (
	"log"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/uihost"

	"gooffice/internal/appinfo"
	"gooffice/internal/command"
	"gooffice/internal/shell"
	"gooffice/internal/store"
	"gooffice/internal/theme"
	"gooffice/internal/widget"
	"gooffice/internal/workspace"
)

func main() {
	st, warnings := store.Open("")
	for _, warning := range warnings {
		log.Print(warning)
		widget.Toast(warning.Error())
	}
	reg := command.New()
	s := shell.New(reg, workspace.New(), st)
	shell.RegisterCommands(reg, s)
	quitOnClose := true
	app := tango.New(tango.Options{Name: appinfo.Name, ID: appinfo.ID, QuitOnLastClose: &quitOnClose})
	app.OnReady(func() {
		_, surface, err := uihost.Open(app, uihost.Options{
			Surface: tango.SurfaceOptions{
				Title:       appinfo.Name,
				Width:       theme.WindowWidth,
				Height:      theme.WindowHeight,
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
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
