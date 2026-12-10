package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/tangoui/tango/sys/screen"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/geom"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/plugin"
	"onepage-office/internal/core/workspace"
)

func TestPPTWPSSpellAndAnimationBrush(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	tab := s.ws.Active()
	tab.Payload = v
	v.goTo(1, false)
	v.insertText("We will accomodate this.", false)
	source := v.view().Selected[0]
	v.edit = nil
	v.current().Timing = &pptx.Timing{Effects: []pptx.Effect{{Shape: source, Kind: "entr", Preset: "10", Trigger: "onClick", DurMs: 800}}}
	v.goTo(0, false)
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.review"))
	click(t, d, a11y.RoleButton, i18n.T("ribbon.toolbar.spelling"))
	click(t, d, a11y.RoleMenuItem, i18n.T("slides.dropdown.review.spell"))
	click(t, d, a11y.RoleButton, fmt.Sprintf(i18n.T("slides.review.slide"), 2, "accomodate"))
	if v.index != 1 || !slices.Equal(v.view().Selected, []int{source}) {
		t.Fatalf("spelling selection = slide %d, shape %v", v.index, v.view().Selected)
	}
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.animations"))
	click(t, d, a11y.RoleButton, i18n.T("slides.parity.animationPainter"))
	v.goTo(0, false)
	v.insertShape("rect")
	target := v.view().Selected[0]
	d.Settle()
	node, ok := d.A11yFind(a11y.RoleGroup, i18n.T("slides.stage.slideEditingArea"))
	if !ok {
		t.Fatal("slide editing area not found")
	}
	bounds := node.Bounds
	r, scale := v.stageRect(geom.R(bounds.X, bounds.Y, bounds.W, bounds.H), tab.Zoom)
	point := v.view().Frame(target).Center()
	d.Click(pptScreen(point, r, scale))
	d.Settle()
	if len(v.wps.animationBrush) != 0 || !slices.ContainsFunc(v.animation(), func(e pptx.Effect) bool {
		return e.Shape == target && e.Preset == "10" && e.DurMs == 800
	}) {
		t.Fatal("animation brush did not copy the entrance effect")
	}
}

func TestPPTWPSViewAndTools(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	s.ws.Active().Payload = v
	var run plugin.Invocation
	s.plugins.runner = testPPTPluginRunner{run: &run}
	s.plugins.items = []plugin.Plugin{{ID: "sample", Buttons: []plugin.Button{
		{ID: "format", Labels: map[string]string{"en": "Sample Add-in"}, Documents: []string{"ppt"}},
	}}}
	d := driverFor(s)
	tab := func(key string) { click(t, d, a11y.RoleTab, i18n.T(key)) }
	button := func(key string) { click(t, d, a11y.RoleButton, i18n.T(key)) }
	tab("ribbon.tab.view")
	button("ribbon.toolbar.ruler")
	button("slides.parity.referenceGuides")
	button("slides.parity.taskPane")
	if !v.flags["ruler"] || !v.flags["referenceGuides"] || !v.flags["taskPane"] {
		t.Fatalf("view flags = %v", v.flags)
	}
	button("shell.commands.close")
	tab("ribbon.tab.tools")
	button("slides.parity.macroSecurity")
	click(t, d, a11y.RoleCheckbox, i18n.T("slides.parity.blockMacros"))
	if !s.macros.disabled {
		t.Fatal("macro execution was not blocked")
	}
	button("shell.commands.close")
	button("slides.parity.addIns")
	click(t, d, a11y.RoleButton, "Sample Add-in")
	if run.PluginID != "sample" || run.ButtonID != "format" {
		t.Fatalf("plugin invocation = %+v", run)
	}
}

type testPPTPluginRunner struct {
	run *plugin.Invocation
}

func (r testPPTPluginRunner) RunPlugin(invocation plugin.Invocation, _ *workspace.Doc) error {
	*r.run = invocation
	return nil
}

func TestPPTWPSIconAndSmartAnimation(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	s.ws.Active().Payload = v
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.insert"))
	click(t, d, a11y.RoleButton, i18n.T("slides.parity.icons"))
	click(t, d, a11y.RoleButton, i18n.T("slides.parity.iconStar"))
	pic := v.view().Shape(v.view().Selected[0]).(*pptx.Pic)
	data, err := v.p.ImageData(v.current(), pic.RelID)
	if err != nil || len(data) == 0 {
		t.Fatalf("icon image = %d bytes, %v", len(data), err)
	}
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.animations"))
	click(t, d, a11y.RoleButton, i18n.T("slides.parity.smartAnimation"))
	if effects := v.animation(); !slices.ContainsFunc(effects, func(e pptx.Effect) bool { return e.Shape == pic.ID && e.Preset == "23" }) {
		t.Fatalf("smart effects = %+v", effects)
	}
	path := filepath.Join(t.TempDir(), "icons.pptx")
	if err := v.p.Save(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	deck, err := pptx.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	objects := deck.Slides[0].Shapes
	got := objects[len(objects)-1].(*pptx.Pic)
	if asset, err := deck.ImageData(deck.Slides[0], got.RelID); err != nil || len(asset) != len(data) {
		t.Fatalf("reopened icon image = %d bytes, %v", len(asset), err)
	}
}

func TestPPTWPSCustomShowAndCountdown(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	s.ws.Active().Payload = v
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.slideShow"))
	button := func(key string) { click(t, d, a11y.RoleButton, i18n.T(key)) }
	field := func(key, value string) {
		click(t, d, a11y.RoleTextbox, i18n.T(key))
		d.Type(value)
	}
	button("slides.parity.countdown")
	field("slides.parity.countdownSeconds", "65")
	button("sheet.advanced.ok")
	button("slides.parity.customShows")
	field("slides.parity.showName", "Sales")
	field("slides.parity.showSlideOrder", "3, 1")
	button("sheet.advanced.ok")
	button("slides.parity.customShows")
	click(t, d, a11y.RoleButton, "Sales")
	button("slides.parity.playCustomShow")
	if show := v.show; show == nil || show.state.Slides[0] != v.p.Slides[2] || show.state.Slides[1] != v.p.Slides[0] ||
		time.Until(show.countdown) < time.Minute {
		t.Fatalf("custom show did not start in the chosen order with its countdown: %+v", show)
	}
}

func TestPPTWPSInsertLinksAndNumbers(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	s.ws.Active().Payload = v
	v.insertShape("rect")
	id := v.view().Selected[0]
	shape := v.view().Shape(id).(*pptx.SpShape)
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.insert"))
	button := func(key string) {
		name := i18n.T(key)
		if _, visible := d.A11yFind(a11y.RoleButton, name); !visible {
			click(t, d, a11y.RoleButton, i18n.T("ribbonview.moreCommands"))
		}
		click(t, d, a11y.RoleButton, name)
	}
	field := func(key, value string) {
		click(t, d, a11y.RoleTextbox, i18n.T(key))
		d.Type(value)
	}
	button("slides.parity.hyperlink")
	click(t, d, a11y.RoleMenuItem, i18n.T("slides.dropdown.insert.web"))
	field("word.insert.address", "https://example.test")
	button("sheet.advanced.ok")
	if address, _ := v.current().ShapeLink(shape); address != "https://example.test" {
		t.Fatalf("address = %q", address)
	}
	button("slides.parity.actionSettings")
	field("slides.parity.slideNumber", "2")
	button("sheet.advanced.ok")
	if _, target := v.current().ShapeLink(shape); target != v.p.Slides[1] {
		t.Fatal("action did not target slide 2")
	}
	button("slides.parity.slideNumber")
	button("ribbon.toolbar.applyToAll")
	s.startPPTShow(v, 0, false)
	r, _ := fitShow(geom.R(0, 0, 1000, 700), v.p)
	x := r.X + float32(shape.Xfrm.OffX+shape.Xfrm.ExtCX/2)/float32(v.p.SlideWEMU)*r.W
	y := r.Y + float32(shape.Xfrm.OffY+shape.Xfrm.ExtCY/2)/float32(v.p.SlideHEMU)*r.H
	if !s.followPPTShowLink(v, v.show, r, geom.Pt(x, y)) || v.show.state.Index != 1 {
		t.Fatalf("show action did not jump: index %d", v.show.state.Index)
	}
	for i, slide := range v.p.Slides {
		last := slide.Shapes[len(slide.Shapes)-1].(*pptx.SpShape)
		if last.Text.Paras[0].Runs[0].FieldType != "slidenum" {
			t.Fatalf("slide %d missing number field", i+1)
		}
	}
}

func TestPPTWPSRibbonGalleriesAndDisplay(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	s.ws.Active().Payload = v
	s.pptDisplays = func() []screen.Display {
		return []screen.Display{{ID: "primary", Name: "Monitor A"}, {ID: "secondary", Name: "Monitor B"}}
	}
	d := driverFor(s)
	tab := func(key string) { click(t, d, a11y.RoleTab, i18n.T(key)) }
	button := func(key string) { click(t, d, a11y.RoleButton, i18n.T(key)) }
	option := func(key string) { click(t, d, a11y.RoleMenuItem, i18n.T(key)) }
	tab("ribbon.tab.design")
	button("ribbon.toolbar.midnight")
	if v.p.Theme.Name != i18n.T("ribbon.toolbar.midnight") {
		t.Fatalf("gallery chose theme %q", v.p.Theme.Name)
	}
	tab("ribbon.tab.transitions")
	button("ribbon.toolbar.fade")
	button("slides.parity.transitionSpeed")
	option("slides.parity.fast")
	if tr := v.current().Transition; tr == nil || tr.Kind != "fade" || tr.DurMs != 250 {
		t.Fatalf("transition = %+v", tr)
	}
	v.view().SelectAll()
	d.Settle()
	tab("ribbon.tab.animations")
	button("slides.parity.effectGallery")
	option("ribbon.toolbar.appear")
	if len(v.animation()) == 0 {
		t.Fatal("gallery did not animate the selection")
	}
	tab("ribbon.tab.slideShow")
	button("slides.parity.showOn")
	click(t, d, a11y.RoleMenuItem, "Monitor B")
	if v.anim.display != "secondary" {
		t.Fatalf("selected display %q", v.anim.display)
	}
}

func TestCapturePPTWPSRibbon(t *testing.T) {
	dir := os.Getenv("ONEPAGE_PPT_WPS_CAPTURE_DIR")
	if dir == "" {
		t.Skip("explicit ribbon screenshot run")
	}
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	s.ws.Active().Payload = v
	v.view().Selected = []int{2}
	v.current().Transition = &pptx.Transition{Kind: "fade", DurMs: 500}
	if err := v.current().AddComment("Editor", "Review", 100, 150, time.Now()); err != nil {
		t.Fatal(err)
	}
	d := ui.NewDriver(s.Draw, ui.DriverOptions{Width: 1760, Height: 840, Accessibility: true})
	d.Settle()
	for _, tab := range []string{"home", "insert", "design", "transitions", "animations", "slideShow", "review", "view", "tools"} {
		click(t, d, a11y.RoleTab, i18n.T("ribbon.tab."+tab))
		if err := d.SavePNG(filepath.Join(dir, tab+".png")); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPPTWPSReviewComments(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	s.ws.Active().Payload = v
	for i, body := range []string{"First note", "Second note"} {
		if err := v.p.Slides[i].AddComment("Editor", body, 70, 90, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	d := driverFor(s)
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.review"))
	button := func(key string) { click(t, d, a11y.RoleButton, i18n.T(key)) }
	button("slides.parity.nextComment")
	if v.index != 1 {
		t.Fatalf("next comment went to slide %d", v.index)
	}
	button("slides.parity.previousComment")
	if v.index != 0 {
		t.Fatalf("previous comment went to slide %d", v.index)
	}
	button("slides.parity.showMarks")
	click(t, d, a11y.RoleMenuItemRadio, i18n.T("slides.dropdown.review.showMarkup"))
	if !v.flags["hideCommentMarks"] {
		t.Fatal("comment marks should be hidden")
	}
	button("slides.parity.deleteComment")
	click(t, d, a11y.RoleMenuItem, i18n.T("slides.parity.deleteComment"))
	if _, ok := d.A11yFind(a11y.RoleDialog, i18n.T("slides.parity.deleteComment")); !ok {
		t.Fatal("delete did not open confirmation")
	}
	button("sheet.advanced.ok")
	if comments, err := v.current().Comments(); err != nil || len(comments) != 0 {
		t.Fatalf("comments after deletion: %v, %v", comments, err)
	}
}

func TestPPTWPSDeckText(t *testing.T) {
	s := newTestShell(t, kind.PPT)
	v := testPresentation(t)
	s.ws.Active().Payload = v
	v.insertText("Hello world 软件", false)
	id := v.view().Selected[0]
	v.edit = nil
	d := driverFor(s)
	find := func(key string) { click(t, d, a11y.RoleTextbox, i18n.T(key)) }
	button := func(key string) { click(t, d, a11y.RoleButton, i18n.T(key)) }
	findText := func() *pptx.SpShape { return v.view().Shape(id).(*pptx.SpShape) }

	button("word.review.replace")
	find("ribbon.toolbar.find")
	d.Type("world")
	find("word.spelling.replaceWith")
	d.Type("team")
	button("word.review.replaceAll")
	if got := findText().Text.PlainText(); got != "Hello team 软件" {
		t.Fatalf("replaced text = %q", got)
	}
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.design"))
	button("slides.parity.unifyFont")
	click(t, d, a11y.RoleMenuItem, i18n.T("slides.dropdown.design.bulkFont"))

	find("ribbon.toolbar.font")
	d.Type("Noto Sans")
	button("sheet.advanced.ok")
	if got := findText().Text.Paras[0].Runs[0].Font; got != "Noto Sans" {
		t.Fatalf("font = %q", got)
	}
	click(t, d, a11y.RoleTab, i18n.T("ribbon.tab.review"))
	button("slides.parity.toTraditional")
	if got := findText().Text.PlainText(); got != "Hello team 軟件" {
		t.Fatalf("converted text = %q", got)
	}
	if !v.travel(false) || findText().Text.PlainText() != "Hello team 软件" {
		t.Fatal("conversion could not be undone")
	}
}
