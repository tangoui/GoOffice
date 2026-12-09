package shell

import (
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/layout"

	"gooffice/internal/core/sheet"
	"gooffice/internal/ui/widget"
)

type xlsProtection struct {
	open, protect  bool
	name, password string
}

func (x *xlsDocument) openProtection(name string) {
	ws := x.book.Sheet(name)
	if ws != nil {
		x.protection = xlsProtection{open: true, protect: !ws.Protected(), name: name}
	}
}

func (s *Shell) drawXLSProtection(c *ui.Context, x *xlsDocument) {
	d := &x.protection
	if !d.open {
		return
	}
	title := "保护工作表"
	if !d.protect {
		title = "撤销工作表保护"
	}
	widget.Dialog(c, &widget.DialogSpec{Title: title, Width: 400, Centered: true,
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				label(c, "密码", 13, s.palette().Ink2)
				ui.Input(c, &d.password).A11yLabel("密码").Password()
			}, layout.Pad(16), layout.Gap(9))
		},
		OnOK: func() bool {
			err := x.mutate(sheet.ProtectSheet{Name: d.name, Password: d.password, Enable: d.protect})
			d.password = ""
			xlsToast(err)
			return err == nil
		},
	}, &d.open)
}
