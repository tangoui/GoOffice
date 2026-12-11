package shell

import (
	"archive/zip"
	"io"
	"path/filepath"
	"testing"

	"github.com/tangoui/tango/ui"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/ooxml/xmlx"
	"onepage-office/internal/core/sheet"
)

func xlsSemanticThemeCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, item := range []struct {
		label, major, minor, accent string
		heavy                       bool
	}{
		{"Office", "Cambria", "Calibri", "4472C4", false}, {"森林", "Georgia", "Arial", "386A41", false}, {"石墨", "Arial", "Arial", "535F72", true},
	} {
		for _, kind := range []string{"主题", "颜色", "字体"} {
			leaf := item.label
			if kind == "字体" {
				leaf = item.major + " / " + item.minor
			}
			tc := semanticCase("page", "主题", kind, leaf)
			tc.check = func(t *testing.T, m ribbonSemanticModel) {
				part := xlsSemanticReadTheme(t, m.book)
				if kind != "字体" {
					accent := part.Child(part.Namespace(), "clrScheme").Child(part.Namespace(), "accent1").Child(part.Namespace(), "srgbClr")
					semanticEqual(t, "accent color", accent.Get("", "val"), item.accent)
				}
				if kind != "颜色" {
					fonts := part.Child(part.Namespace(), "fontScheme")
					semanticEqual(t, "major font", fonts.Child(part.Namespace(), "majorFont").Child(part.Namespace(), "latin").Get("", "typeface"), item.major)
					semanticEqual(t, "minor font", fonts.Child(part.Namespace(), "minorFont").Child(part.Namespace(), "latin").Get("", "typeface"), item.minor)
				}
			}
			cases = append(cases, tc)
		}
	}
	for _, label := range []string{"细线", "粗线"} {
		tc := semanticCase("page", "主题", "效果", label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			part := xlsSemanticReadTheme(t, m.book)
			ns := part.Namespace()
			lines := part.Child(ns, "fmtScheme").Child(ns, "lnStyleLst").Elements(ns, "ln")
			if len(lines) != 3 {
				t.Fatalf("theme line count = %d", len(lines))
			}
			for i, want := range []int{6350, 12700, 19050} {
				if label == "粗线" {
					want *= 2
				}
				semanticEqual(t, "themed line width", lines[i].Int("", "w"), want)
			}
		}
		cases = append(cases, tc)
	}
	for _, item := range []struct{ label, header, stripe string }{
		{"蓝色表格", "4472C4", "DDEBF7"}, {"绿色表格", "70AD47", "E2EFDA"}, {"橙色表格", "ED7D31", "FCE4D6"},
		{"灰色表格", "7F7F7F", "EDEDED"}, {"清除表格样式", "", ""},
	} {
		tc := semanticCase("home", "表格样式", item.label)
		tc.setup = func(t *testing.T, s *Shell) {
			xlsSemanticSelect(t, s, "A1:C4", sheet.SetStyle{Sheet: "Sheet1", Rng: xlsRange(0, 0, 3, 2), Patch: sheet.StylePatch{Fill: xlsPtr("987654")}})
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.ActiveSheet()
			semanticEqual(t, "header shade", m.book.Style(ws.Cell(0, 0).StyleID).Fill, item.header)
			semanticEqual(t, "stripe shade", m.book.Style(ws.Cell(1, 0).StyleID).Fill, item.stripe)
		}
		cases = append(cases, tc)
	}
	for _, item := range []struct{ label, fill, color string }{
		{"标题", "", "1F4E78"}, {"良好", "E2F0D9", "375623"}, {"警示", "FCE8E6", "9C0006"},
	} {
		tc := semanticCase("home", "单元格样式", item.label)
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.ActiveSheet()
			style := m.book.Style(ws.Cell(1, 1).StyleID)
			semanticEqual(t, "style color", style.Font.Color, item.color)
			semanticEqual(t, "style fill", style.Fill, item.fill)
			if item.label == "标题" {
				semanticEqual(t, "bold title", style.Font.Bold, true)
			}
		}
		cases = append(cases, tc)
	}
	link := semanticCase("insert", "超链接")
	link.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "A2") }
	link.fill = func(t *testing.T, d *ui.Driver) {
		semanticType(t, d, i18n.T("word.insert.address"), "https://example.com/office?a=2")
	}
	link.check = func(t *testing.T, m ribbonSemanticModel) {
		semanticEqual(t, "link URL", m.book.SheetLink("Sheet1", sheet.Ref{Row: 1}), "https://example.com/office?a=2")
		semanticEqual(t, "cell content retained", m.book.ActiveSheet().Cell(1, 0).Value.Str, "Apple 中文")
	}
	cases = append(cases, link)
	for _, label := range []string{"横排文本框", "竖排文本框"} {
		tc := semanticCase("insert", "文本框", label)
		tc.setup = func(t *testing.T, s *Shell) { xlsSemanticSelect(t, s, "E2") }
		tc.fill = func(t *testing.T, d *ui.Driver) {
			semanticType(t, d, i18n.T("ribbon.toolbar.textBox"), "Sheet audit textbox")
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			items := m.book.DrawingObjects("Sheet1")
			if len(items) != 1 {
				t.Fatalf("drawings = %v", items)
			}
			item := items[0]
			semanticEqual(t, "textbox text", item.Text, "Sheet audit textbox")
			semanticEqual(t, "textbox orientation", item.Vertical, label == "竖排文本框")
		}
		cases = append(cases, tc)
	}
	image := semanticCase("page", "背景", "设置背景图片…")
	image.check = func(t *testing.T, m ribbonSemanticModel) {
		img := m.book.ActiveSheet().Background()
		if img == nil {
			t.Fatal("background image missing")
		}
		semanticEqual(t, "background pixel dimensions", [2]int{img.Bounds().Dx(), img.Bounds().Dy()}, [2]int{32, 24})
	}
	cases = append(cases, image)
	return cases
}

func xlsSemanticReadTheme(t *testing.T, book *sheet.Workbook) *xmlx.Node {
	t.Helper()
	path := filepath.Join(t.TempDir(), "theme.xlsx")
	if err := book.WriteCopy(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	reader, err := z.Open("xl/theme/theme1.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	raw, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	root, err := xmlx.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return root.Child(root.Namespace(), "themeElements")
}
