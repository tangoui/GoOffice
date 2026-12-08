package main

import (
	"image/color"
	"log"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/theme"
	"github.com/tangoui/tango/uihost"

	"gooffice/internal/appinfo"
)

func main() {
	style := theme.AntDesign()
	style.BgLayout = color.NRGBA{R: 0xf7, G: 0xf8, B: 0xfa, A: 0xff}

	quitOnClose := true
	app := tango.New(tango.Options{Name: appinfo.Name, ID: appinfo.ID, QuitOnLastClose: &quitOnClose})
	app.OnReady(func() {
		_, _, err := uihost.Open(app, uihost.Options{Surface: tango.SurfaceOptions{
			Title:     appinfo.Name,
			Width:     1400,
			Height:    900,
			MinWidth:  1024,
			MinHeight: 680,
			Resizable: true,
			Centered:  true,
		}}, func(*ui.Context) {}, ui.RunnerOptions{Theme: style})
		if err != nil {
			log.Fatal(err)
		}
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
