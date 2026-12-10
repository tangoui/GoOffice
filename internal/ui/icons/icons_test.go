package icons

import (
	"image/color"
	"strings"
	"testing"

	"github.com/tangoui/tango/ui/geom"
	"github.com/tangoui/tango/ui/icon"
	"github.com/tangoui/tango/ui/paint"
)

const prototypeNames = `
select hand hl ul note text pen sign stamp find side sideR ai merge split zip conv ocr
lock water play bold italic strike sup sub grow shrink clear cur thou decup decdn count
symbol eq first last prev next fx fcolor hilite fill al alc ar aj list olist indent
outdent spacing border mergec wrap pct cond tstyle insrow delrow sort filter sum freeze
chart pie pivot table image shape textbox link header pagenum margin orient paper cols
toc foot track check x compare comment newslide layout trans anim speaker timer save
undo redo print rotate crop extract inspage delpage trash eye grid read page1 fit paste
cut copy brush filld dup valid group up down moon gear clock star starf folder box home
menu share open new saveas info close pagebreak cmd minus2 plus2 dot
pdf-add-text pdf-correction-fluid`

func TestAllPrototypeIconsRegistered(t *testing.T) {
	Register()
	for _, name := range strings.Fields(prototypeNames) {
		t.Run(name, func(t *testing.T) {
			ic := icon.ByName(name)
			if ic == nil {
				t.Fatal("icon missing from Tango registry")
			}
			var list paint.List
			icon.Draw(&list, ic, geom.R(0, 0, 24, 24), color.NRGBA{A: 255}, 0)
			renderer := paint.NewCPU()
			if err := renderer.Render(&list, geom.Size{W: 24, H: 24}, 1); err != nil {
				t.Fatal(err)
			}
			for y := range 24 {
				for x := range 24 {
					if renderer.Image().RGBAAt(x, y).A != 0 {
						return
					}
				}
			}
			t.Error("registered icon draws no visible pixels")
		})
	}
}

func TestScalePath(t *testing.T) {
	for _, tt := range []struct{ path, want string }{
		{"M2 4h3.5a1 1 0 010 2", "M3 6h5.25a1.5 1.5 0 010 3"},
		{"M0 0A3 4 30 01-2.4,2 1 2 45 1 0 3 4z", "M0 0A4.5 6 30 01-3.6,3 1.5 3 45 1 0 4.5 6z"},
		{"M.5-.5l1e-2,.25z", "M0.75-0.75l0.015,0.375z"},
	} {
		if got := ScalePath(tt.path, 1.5); got != tt.want {
			t.Errorf("ScalePath(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}
