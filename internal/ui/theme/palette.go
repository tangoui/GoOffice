package theme

import (
	"image/color"

	"onepage-office/internal/core/kind"
)

type Palette struct {
	Page, App, Panel, Panel2, Hover       color.NRGBA
	Line, Line2, Hair                     color.NRGBA
	Ink, Ink2, Ink3, Ink4                 color.NRGBA
	Accent, AccentH, AccentSoft, OnAccent color.NRGBA
	PDF, XLS, DOC, PPT, MD                color.NRGBA
	OK, Warn, Err, Desk, Paper, PaperInk  color.NRGBA
}

func Light() Palette {
	return Palette{
		Page: rgb(0xeceef2), App: rgb(0xf7f8fa), Panel: rgb(0xffffff), Panel2: rgb(0xf2f3f5), Hover: rgb(0xeef0f3),
		Line: rgb(0xe5e6eb), Line2: rgb(0xc9cdd4), Hair: rgb(0xf0f0f0),
		Ink: rgb(0x1d2129), Ink2: rgb(0x4e5969), Ink3: rgb(0x86909c), Ink4: rgb(0xc9cdd4),
		Accent: rgb(0x5d87ff), AccentH: rgb(0x4a6fd8), AccentSoft: rgb(0xeef2ff), OnAccent: rgb(0xffffff),
		PDF: rgb(0xe5484d), XLS: rgb(0x1f9d55), DOC: rgb(0x2b6cf0), PPT: rgb(0xe8590c), MD: rgb(0x7c5cff),
		OK: rgb(0x00b42a), Warn: rgb(0xff7d00), Err: rgb(0xf53f3f),
		Desk: rgb(0xe6e8ec), Paper: rgb(0xffffff), PaperInk: rgb(0x1f2328),
	}
}

func Dark() Palette {
	return Palette{
		Page: rgb(0x121418), App: rgb(0x17191f), Panel: rgb(0x20232b), Panel2: rgb(0x262a33), Hover: rgb(0x2a2f39),
		Line: rgb(0x363b46), Line2: rgb(0x4b5260), Hair: rgb(0x2c313b),
		Ink: rgb(0xedf0f7), Ink2: rgb(0xc5cad5), Ink3: rgb(0x98a1b3), Ink4: rgb(0x6f7889),
		Accent: rgb(0x7c9eff), AccentH: rgb(0x9db6ff), AccentSoft: rgb(0x2a3554), OnAccent: rgb(0x111827),
		PDF: rgb(0xff6b70), XLS: rgb(0x3cc47a), DOC: rgb(0x6e9bff), PPT: rgb(0xff8a4c), MD: rgb(0xa48bff),
		OK: rgb(0x3cc47a), Warn: rgb(0xf0a347), Err: rgb(0xf76965),
		Desk: rgb(0x101216), Paper: rgb(0xffffff), PaperInk: rgb(0x1f2328),
	}
}

func HighContrast() Palette {
	return Palette{
		Page: rgb(0x000000), App: rgb(0x000000), Panel: rgb(0x101010), Panel2: rgb(0x171717), Hover: rgb(0x242424),
		Line: rgb(0xffffff), Line2: rgb(0xffffff), Hair: rgb(0xd0d0d0),
		Ink: rgb(0xffffff), Ink2: rgb(0xf4f4f4), Ink3: rgb(0xe2e2e2), Ink4: rgb(0xc7c7c7),
		Accent: rgb(0xffdf43), AccentH: rgb(0xffef99), AccentSoft: rgb(0x272100), OnAccent: rgb(0x000000),
		PDF: rgb(0xffafb7), XLS: rgb(0xa1f8b6), DOC: rgb(0xabd6ff), PPT: rgb(0xffc68a), MD: rgb(0xe2ceff),
		OK: rgb(0xa1f8b6), Warn: rgb(0xffdf43), Err: rgb(0xffafb7),
		Desk: rgb(0x000000), Paper: rgb(0xffffff), PaperInk: rgb(0x000000),
	}
}

func (p Palette) Kind(k kind.Kind) color.NRGBA {
	switch k {
	case kind.PDF:
		return p.PDF
	case kind.XLS:
		return p.XLS
	case kind.DOC:
		return p.DOC
	case kind.PPT:
		return p.PPT
	case kind.AI:
		return p.MD
	default:
		return p.Accent
	}
}

func (p Palette) KindSoft(k kind.Kind) color.NRGBA {
	return p.KindTint(k, p.Panel)
}

// KindTint composites the prototype's 12% accent over a particular surface.
func (p Palette) KindTint(k kind.Kind, background color.NRGBA) color.NRGBA {
	c := p.Kind(k)
	mix := func(fg, bg uint8) uint8 {
		return uint8((12*int(fg) + 88*int(bg) + 50) / 100)
	}
	return color.NRGBA{R: mix(c.R, background.R), G: mix(c.G, background.G), B: mix(c.B, background.B), A: 255}
}

func rgb(hex uint32) color.NRGBA {
	return color.NRGBA{R: uint8(hex >> 16), G: uint8(hex >> 8), B: uint8(hex), A: 255}
}
