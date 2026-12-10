// Command budget installs native annotations onto the printed M1 prototype.
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"strings"
	"time"
	"unicode"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"onepage-office/internal/core/pdf/engine"
)

func main() {
	variant := flag.String("variant", "budget", "budget, tools, stamp or encrypted")
	flag.Parse()
	if flag.NArg() != 2 {
		log.Fatal("usage: budget [-variant mode] input.pdf output.pdf")
	}
	if err := create(context.Background(), *variant, flag.Arg(0), flag.Arg(1)); err != nil {
		log.Fatal(err)
	}
}

func create(ctx context.Context, variant, input, output string) error {
	if variant == "encrypted" {
		conf := model.NewAESConfiguration("1234", "fixture-owner", 128)
		return api.EncryptFile(ctx, input, output, conf)
	}
	eng, err := engine.New(engine.Options{Instances: 1, Interpreter: true})
	if err != nil {
		return err
	}
	defer eng.Close()
	doc, err := eng.Open(ctx, input, "")
	if err != nil {
		return err
	}
	defer doc.Close()
	switch variant {
	case "budget":
		err = addBudgetAnnotations(ctx, doc)
	case "tools":
		err = addToolExamples(ctx, doc)
	case "stamp":
		err = addBudgetStamp(ctx, doc)
	default:
		return fmt.Errorf("unknown fixture variant %q", variant)
	}
	if err != nil {
		return err
	}
	return doc.Save(ctx, output)
}

func addBudgetAnnotations(ctx context.Context, doc engine.Doc) error {
	if doc.PageCount() != 3 {
		return fmt.Errorf("budget has %d pages, want 3", doc.PageCount())
	}
	zone := time.FixedZone("CST", 8*3600)
	for _, example := range []struct {
		id, kind, author, text, comment string
		page, minute                    int
		color                           color.NRGBA
	}{
		{"a1", "highlight", "张明远", "研发投入占比首次超过 30%", "这个比例要在董事会上重点说明", 0, 40, color.NRGBA{R: 255, G: 214, A: 107}},
		{"a2", "underline", "李婷", "预计全年净增 1.2 亿元", "口径和财务部确认过吗？", 0, 41, color.NRGBA{R: 245, G: 63, B: 63, A: 255}},
		{"a3", "note", "张明远", "华东区的数据下周会更新，先用这一版", "", 1, 42, color.NRGBA{R: 255, G: 184, A: 255}},
		{"a4", "highlight", "李婷", "云服务成本下降 18%", "", 1, 44, color.NRGBA{G: 180, B: 42, A: 56}},
	} {
		a := engine.Annot{ID: example.id, Type: example.kind, Author: example.author, Contents: example.text, Comment: example.comment, Color: example.color, Width: 1.5, Opacity: 1,
			Modified: time.Date(2026, 12, 8, 9, example.minute, 0, 0, zone)}
		if example.kind == "note" {
			w, h := doc.PageSize(example.page)
			a.Rect = box(w*.93-16, h*.09, 16, 16)
		} else {
			page, err := doc.Text(ctx, example.page)
			if err != nil {
				return err
			}
			start, end, matched := fixtureTextRange(page, example.text)
			if matched {
				a.QuadRects = page.Rects(start, end)
			}
			if len(a.QuadRects) == 0 {
				return fmt.Errorf("no visible text for %q on page %d", example.text, example.page+1)
			}
			a.Rect = a.QuadRects[0]
			for _, r := range a.QuadRects[1:] {
				a.Rect.Min.X = min(a.Rect.Min.X, r.Min.X)
				a.Rect.Min.Y = min(a.Rect.Min.Y, r.Min.Y)
				a.Rect.Max.X = max(a.Rect.Max.X, r.Max.X)
				a.Rect.Max.Y = max(a.Rect.Max.Y, r.Max.Y)
			}
		}
		if _, err := doc.AddAnnot(ctx, example.page, a); err != nil {
			return err
		}
		if a.ID == "a1" {
			reply := engine.Annot{ID: "a1-reply", Type: "note", Author: "李婷", Contents: "好的，我在 PPT 里单独做一页。", ReplyTo: a.ID, Rect: a.Rect, Opacity: 1, Color: a.Color,
				Modified: time.Date(2026, 12, 8, 10, 2, 0, 0, zone)}
			if _, err := doc.AddAnnot(ctx, example.page, reply); err != nil {
				return err
			}
		}
	}
	return nil
}

func box(x, y, w, h float64) engine.Rect {
	return engine.Rect{Min: engine.Point{X: x, Y: y}, Max: engine.Point{X: x + w, Y: y + h}}
}

func addBudgetStamp(ctx context.Context, doc engine.Doc) error {
	_, err := doc.AddAnnot(ctx, 2, engine.Annot{ID: "stamp", Type: "stamp", Author: "张明远", Contents: "已审核", Color: color.NRGBA{R: 229, G: 72, B: 77, A: 255}, FontSize: 16, Opacity: .85, Rect: box(381, 522, 137, 52)})
	return err
}

func addToolExamples(ctx context.Context, doc engine.Doc) error {
	imageData := image.NewNRGBA(image.Rect(0, 0, 80, 50))
	for y := range 50 {
		for x := range 80 {
			imageData.SetNRGBA(x, y, color.NRGBA{R: uint8(70 + 2*x), G: uint8(80 + 3*y), B: 200, A: 255})
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, imageData); err != nil {
		return err
	}
	for i, kind := range []string{"rect", "ellipse", "line", "arrow", "ink", "text", "image", "link", "strike"} {
		x, y := float64(76+(i%3)*155), float64(460+(i/3)*58)
		a := engine.Annot{ID: "tool-" + kind, Type: kind, Author: "张明远", Color: color.NRGBA{R: 229, G: 72, B: 77, A: 255}, Width: 2, Opacity: 1, Rect: box(x, y, 100, 28)}
		switch kind {
		case "rect":
			a.Fill = color.NRGBA{R: 93, G: 135, B: 255, A: 46}
		case "ink":
			a.Ink = [][]engine.Point{{{X: x, Y: y + 12}, {X: x + 25, Y: y + 21}, {X: x + 38, Y: y + 2}, {X: x + 74, Y: y + 18}}}
		case "text":
			a.Contents = "预算批注"
			a.FontSize = 15
			a.Color = color.NRGBA{R: 17, G: 24, B: 39, A: 255}
		case "image":
			a.Image = data.Bytes()
		case "link":
			a.Destination = 2
		}
		if _, err := doc.AddAnnot(ctx, 0, a); err != nil {
			return err
		}
	}
	return nil
}

func fixtureTextRange(page engine.PageText, target string) (int, int, bool) {
	var text []rune
	var mapping []int
	for i, r := range page.Runes {
		if !unicode.IsSpace(r) {
			text = append(text, r)
			mapping = append(mapping, i)
		}
	}
	needle := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, target)
	if needle == "" {
		return 0, 0, false
	}
	haystack := string(text)
	at := strings.Index(haystack, needle)
	if at < 0 {
		return 0, 0, false
	}
	first := len([]rune(haystack[:at]))
	return mapping[first], mapping[first+len([]rune(needle))-1] + 1, true
}
