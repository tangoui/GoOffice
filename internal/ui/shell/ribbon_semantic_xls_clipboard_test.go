package shell

import (
	"bytes"
	"testing"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"

	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/sheet"
)

func xlsSemanticClipboardCases() []ribbonSemanticCase {
	var cases []ribbonSemanticCase
	for _, label := range []string{
		"粘贴", "粘贴数值", "粘贴公式", "无边框", "转置", "粘贴数值到可见单元格", "粘贴为图片", "粘贴为无格式文本", "选择性粘贴…",
	} {
		tc := semanticCase("home", "粘贴", label)
		tc.setup = func(t *testing.T, s *Shell) {
			x := s.activeXLS()
			borders := [4]sheet.BorderSide{{Style: 1, Color: "123456"}, {}, {}, {}}
			xlsSemanticSelect(t, s, "B2:C2",
				sheet.SetStyle{Sheet: "Sheet1", Rng: xlsRange(1, 1, 1, 2), Patch: sheet.StylePatch{Fill: xlsPtr("ABCDEF"), Border: &borders}},
				sheet.SetCells{Sheet: "Sheet1", At: sheet.Ref{Row: 1, Col: 2}, Cells: [][]sheet.Cell{{{Formula: "B2*2"}}}},
				sheet.SetCells{Sheet: "Sheet1", At: sheet.Ref{Row: 1, Col: 5}, Cells: [][]sheet.Cell{{{Value: sheet.Value{Kind: sheet.Number, Num: 4}}}}},
			)
			x.recalc(nil)
			var err error
			x.clip, err = x.buildClip(false)
			if err != nil {
				t.Fatal(err)
			}
			xlsSemanticSelect(t, s, "E2")
		}
		tc.clipboard = func(s *Shell) string { return s.activeXLS().clip.tsv }
		if label == "选择性粘贴…" {
			tc.fill = func(t *testing.T, d *ui.Driver) {
				click(t, d, a11y.RoleRadio, i18n.T("ribbon.toolbar.number"))
				click(t, d, a11y.RoleCheckbox, i18n.T("sheet.clipboard.transpose"))
			}
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			ws := m.book.ActiveSheet()
			if label == "粘贴为图片" {
				drawings := m.book.DrawingObjects("Sheet1")
				if len(drawings) != 1 || !bytes.HasPrefix(drawings[0].Picture, []byte("\x89PNG")) {
					t.Fatal("expected an embedded clipboard PNG")
				}
				return
			}
			if label == "粘贴为无格式文本" {
				semanticEqual(t, "plain text", ws.Cell(1, 4).Value, sheet.Value{Kind: sheet.String, Str: "9"})
				semanticEqual(t, "plain formula result", ws.Cell(1, 5).Value, sheet.Value{Kind: sheet.String, Str: "18"})
				semanticEqual(t, "plain style", m.book.Style(ws.Cell(1, 4).StyleID).Fill, "")
				return
			}
			semanticEqual(t, "first value", ws.Cell(1, 4).Value.Num, 9.0)
			out := ws.Cell(1, 5)
			if label == "转置" || label == "选择性粘贴…" {
				out = ws.Cell(2, 4)
			}
			if label == "转置" {
				semanticEqual(t, "relative references translated to destination", out.Formula, "D3*2")
				semanticEqual(t, "translated formula result", out.Value.Num, 0.0)
			} else {
				semanticEqual(t, "formula result", out.Value.Num, 18.0)
			}
			switch label {
			case "粘贴数值", "粘贴数值到可见单元格", "选择性粘贴…":
				semanticEqual(t, "no copied formula", out.Formula, "")
			case "转置":
				if out.Formula == "" {
					t.Fatal("formula missing after transposition")
				}
			default:
				semanticEqual(t, "translated copied formula", out.Formula, "E2*2")
			}
			st := m.book.Style(ws.Cell(1, 4).StyleID)
			switch label {
			case "粘贴", "转置":
				semanticEqual(t, "fill retained", st.Fill, "ABCDEF")
				semanticEqual(t, "border retained", st.Border[0].Style, 1)
			case "无边框":
				semanticEqual(t, "fill retained", st.Fill, "ABCDEF")
				semanticEqual(t, "border removed", st.Border[0].Style, 0)
			}
		}
		cases = append(cases, tc)
	}
	for _, entry := range []struct{ label, fmt string }{
		{"货币", "¥#,##0.00"}, {"百分比", "0.0%"}, {"千分位", "#,##0"}, {"增加小数位", "0.000"}, {"减少小数位", "0.0"},
	} {
		tc := semanticCase("home", entry.label)
		tc.setup = func(t *testing.T, s *Shell) {
			xlsSemanticSelect(t, s, "B2", sheet.SetStyle{Sheet: "Sheet1", Rng: xlsRange(1, 1, 1, 1), Patch: sheet.StylePatch{NumFmt: xlsPtr("0.00")}})
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "number format", m.book.Style(m.book.ActiveSheet().Cell(1, 1).StyleID).NumFmt, entry.fmt)
		}
		cases = append(cases, tc)
	}
	for _, entry := range []struct {
		label string
		want  float64
	}{{"增大字号", 16}, {"减小字号", 14}} {
		tc := semanticCase("home", entry.label)
		tc.setup = func(t *testing.T, s *Shell) {
			xlsSemanticSelect(t, s, "B2", sheet.SetStyle{Sheet: "Sheet1", Rng: xlsRange(1, 1, 1, 1), Patch: sheet.StylePatch{FontSize: xlsPtr(15.0)}})
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "font size", m.book.Style(m.book.ActiveSheet().Cell(1, 1).StyleID).Font.Size, entry.want)
		}
		cases = append(cases, tc)
	}
	for _, entry := range []struct {
		label string
		want  int
	}{{"增加缩进", 3}, {"减少缩进", 1}} {
		tc := semanticCase("home", entry.label)
		tc.setup = func(t *testing.T, s *Shell) {
			xlsSemanticSelect(t, s, "B2", sheet.SetStyle{Sheet: "Sheet1", Rng: xlsRange(1, 1, 1, 1), Patch: sheet.StylePatch{Indent: xlsPtr(2)}})
		}
		tc.check = func(t *testing.T, m ribbonSemanticModel) {
			semanticEqual(t, "indent", m.book.Style(m.book.ActiveSheet().Cell(1, 1).StyleID).Indent, entry.want)
		}
		cases = append(cases, tc)
	}
	return cases
}
