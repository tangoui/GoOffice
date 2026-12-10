package pdf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"onepage-office/internal/core/ooxml/dml"
	"onepage-office/internal/core/ooxml/docx"
	"onepage-office/internal/core/ooxml/pptx"
	"onepage-office/internal/core/pdf/atomicfile"
	"onepage-office/internal/core/pdf/engine"

	"github.com/xuri/excelize/v2"
	"golang.org/x/image/tiff"
)

type Format string

const (
	Word       Format = "doc"
	Excel      Format = "xls"
	PowerPoint Format = "ppt"
	Images     Format = "img"
	Text       Format = "txt"
)

type Options struct {
	Kind                                   Format
	Pages                                  []int // zero-based; empty uses all pages
	DPI                                    int
	ImageFormat                            string
	Flowing, WholePage, Overlay, LongImage bool
	Progress                               func(page, total int)
}

func Convert(ctx context.Context, doc engine.Doc, destination string, opt Options) ([]string, error) {
	if destination == "" {
		return nil, errors.New("请选择保存位置")
	}
	pages := opt.Pages
	if len(pages) == 0 {
		pages = make([]int, doc.PageCount())
		for i := range pages {
			pages[i] = i
		}
	}
	for _, i := range pages {
		if i < 0 || i >= doc.PageCount() {
			return nil, engine.ErrPage
		}
	}
	if len(pages) == 0 {
		return nil, engine.ErrPage
	}
	switch opt.Kind {
	case Images:
		return writeImages(ctx, doc, destination, pages, opt)
	case PowerPoint:
		return []string{destination}, writeSlides(ctx, doc, destination, pages, opt)
	case Word, Excel, Text:
		content := make([]pageContent, 0, len(pages))
		for _, n := range pages {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			t, err := doc.Text(ctx, n)
			if err != nil {
				return nil, err
			}
			w, h := doc.PageSize(n)
			content = append(content, analyzePage(t, w, h))
			reportProgress(opt, len(content), len(pages))
		}
		switch opt.Kind {
		case Word:
			return []string{destination}, writeWord(ctx, doc, destination, pages, content, opt)
		case Excel:
			return []string{destination}, writeSpreadsheet(ctx, destination, content, opt)
		default:
			return []string{destination}, writeText(ctx, destination, content)
		}
	}
	return nil, errors.New("未知的转换格式")
}

func reportProgress(options Options, page, total int) {
	if options.Progress != nil {
		options.Progress(page, total)
	}
}

func writeWord(ctx context.Context, source engine.Doc, destination string, pages []int, content []pageContent, opt Options) error {
	doc := docx.New()
	doc.EnsureStyle(docx.Style{ID: "Heading1", Name: "heading 1", Kind: "paragraph", Paragraph: docx.ParaProps{OutlineLevel: 0, OutlineSet: true}, Run: docx.RunProps{Bold: true, SizeHalfPt: 40}})
	doc.EnsureStyle(docx.Style{ID: "Heading2", Name: "heading 2", Kind: "paragraph", Paragraph: docx.ParaProps{OutlineLevel: 1, OutlineSet: true}, Run: docx.RunProps{Bold: true, SizeHalfPt: 30}})
	var blocks []docx.Block
	bullet := 0
	for i, page := range content {
		if err := ctx.Err(); err != nil {
			return err
		}
		start := len(blocks)
		for _, item := range page.items {
			if len(item.rows) != 0 {
				blocks = append(blocks, wordTable(item.rows))
				continue
			}
			p := wordPara(item.text)
			if startsBullet(item.text) {
				if bullet == 0 {
					bullet = doc.AddNumbering([]docx.NumberLevel{{Start: 1, Format: "bullet", Text: "•"}})
				}
				p = wordPara(strings.TrimSpace(strings.TrimLeft(item.text, "•–-")))
				p.Props.NumID = bullet
			}
			switch item.heading {
			case 1:
				p.Props.StyleID = "Heading1"
			case 2:
				p.Props.StyleID = "Heading2"
			}
			blocks = append(blocks, p)
		}
		if start < len(blocks) {
			pictures, err := wordPictures(ctx, source, pages[i], doc)
			if err != nil {
				return err
			}
			blocks = append(blocks, pictures...)
		}
		if start == len(blocks) && page.header == "" && page.footer == "" {
			img, err := source.Render(ctx, pages[i], 1.4, engine.RenderOpt{})
			if err != nil {
				return err
			}
			var pngData bytes.Buffer
			if err := png.Encode(&pngData, img); err != nil {
				return err
			}
			w, h := source.PageSize(pages[i])
			s := min(1, 460/w)
			blocks = append(blocks, &docx.Paragraph{Inlines: []docx.Inline{&docx.Image{
				RelID: doc.AddImage(pngData.Bytes(), "png"), WidthEMU: int64(w * s * 12700), HeightEMU: int64(h * s * 12700),
			}}})
		}
		if i > 0 && start < len(blocks) && !opt.Flowing {
			if p, ok := blocks[start].(*docx.Paragraph); ok {
				p.Props.PageBreakBefore = true
			}
		}
		if i == 0 {
			if page.header != "" {
				if err := doc.SetHeaderFooter(0, "default", false, []docx.Block{wordPara(page.header)}); err != nil {
					return err
				}
			}
			if page.footer != "" {
				if err := doc.SetHeaderFooter(0, "default", true, []docx.Block{wordPara(page.footer)}); err != nil {
					return err
				}
			}
		}
	}
	doc.ReplaceBlocks(0, 0, blocks)
	return doc.Save(ctx, destination)
}

func wordPictures(ctx context.Context, source engine.Doc, index int, doc *docx.Document) ([]docx.Block, error) {
	regions, err := engine.ImageRegions(ctx, source, index)
	if err != nil || len(regions) == 0 {
		return nil, err
	}
	raster, err := source.Render(ctx, index, 1.5, engine.RenderOpt{})
	if err != nil {
		return nil, err
	}
	w, h := source.PageSize(index)
	sx, sy := float64(raster.Bounds().Dx())/w, float64(raster.Bounds().Dy())/h
	var pictures []docx.Block
	for _, r := range regions {
		pixel := image.Rect(int(math.Floor(r.Min.X*sx)), int(math.Floor(r.Min.Y*sy)), int(math.Ceil(r.Max.X*sx)), int(math.Ceil(r.Max.Y*sy))).Intersect(raster.Bounds())
		if pixel.Empty() {
			continue
		}
		var bitmap bytes.Buffer
		if err := png.Encode(&bitmap, raster.SubImage(pixel)); err != nil {
			return nil, err
		}
		width, height := r.Max.X-r.Min.X, r.Max.Y-r.Min.Y
		scale := min(1, 460/width)
		pictures = append(pictures, &docx.Paragraph{Inlines: []docx.Inline{&docx.Image{
			RelID: doc.AddImage(bitmap.Bytes(), "png"), WidthEMU: int64(width * scale * 12700), HeightEMU: int64(height * scale * 12700),
		}}})
	}
	return pictures, nil
}

func wordPara(s string) *docx.Paragraph {
	return &docx.Paragraph{Inlines: []docx.Inline{&docx.Run{Text: s}}}
}

func wordTable(rows [][]string) *docx.Table {
	t := &docx.Table{Grid: make([]int, len(rows[0]))}
	for i := range t.Grid {
		t.Grid[i] = 9000 / len(t.Grid)
	}
	t.Props.Borders = make(map[string]docx.Border)
	for _, edge := range []string{"top", "bottom", "left", "right", "insideH", "insideV"} {
		t.Props.Borders[edge] = docx.Border{Style: "single", Color: "D0D4DA", SizeEighthPt: 4}
	}
	for i, row := range rows {
		out := docx.Row{Header: i == 0}
		for _, value := range row {
			out.Cells = append(out.Cells, docx.TableCell{Blocks: []docx.Block{wordPara(value)}})
		}
		t.Rows = append(t.Rows, out)
	}
	return t
}

func writeSpreadsheet(ctx context.Context, path string, pages []pageContent, opt Options) error {
	f := excelize.NewFile()
	defer f.Close()
	var sheets int
	write := func(name string, rows [][]string) error {
		sheets++
		if sheets == 1 {
			if err := f.SetSheetName("Sheet1", name); err != nil {
				return err
			}
		} else if _, err := f.NewSheet(name); err != nil {
			return err
		}
		for r, row := range rows {
			if err := ctx.Err(); err != nil {
				return err
			}
			for c, s := range row {
				ref, err := excelize.CoordinatesToCellName(c+1, r+1)
				if err != nil {
					return err
				}
				var v any = s
				if n, err := strconv.ParseFloat(s, 64); err == nil && (len(s) < 2 || s[0] != '0' || s[1] == '.') {
					v = n
				}
				if err := f.SetCellValue(name, ref, v); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for page, p := range pages {
		var all [][]string
		for _, item := range p.items {
			if opt.WholePage {
				if len(item.rows) != 0 {
					all = append(all, item.rows...)
				} else {
					all = append(all, []string{item.text})
				}
			} else if len(item.rows) != 0 {
				if err := write(fmt.Sprintf("表格 %d", sheets+1), item.rows); err != nil {
					return err
				}
			}
		}
		if opt.WholePage {
			if err := write(fmt.Sprintf("第 %d 页", page+1), all); err != nil {
				return err
			}
		}
	}
	if sheets == 0 {
		return errors.New("没有识别到表格")
	}
	return atomicfile.Write(ctx, path, func(w io.Writer) error { return f.Write(w) })
}

func writeText(ctx context.Context, path string, pages []pageContent) error {
	return atomicfile.Write(ctx, path, func(w io.Writer) error {
		for i, p := range pages {
			if i != 0 {
				if _, err := io.WriteString(w, "\n\f\n"); err != nil {
					return err
				}
			}
			for _, b := range p.items {
				if err := ctx.Err(); err != nil {
					return err
				}
				content := b.text
				if len(b.rows) != 0 {
					var lines []string
					for _, row := range b.rows {
						lines = append(lines, strings.Join(row, "\t"))
					}
					content = strings.Join(lines, "\n")
				}
				if _, err := fmt.Fprintln(w, content); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func writeSlides(ctx context.Context, doc engine.Doc, path string, pages []int, opt Options) error {
	pres := pptx.New()
	w, h := doc.PageSize(pages[0])
	pres.SlideWEMU, pres.SlideHEMU = int64(w*12700), int64(h*12700)
	for pos, n := range pages {
		im, err := doc.Render(ctx, n, 1.5, engine.RenderOpt{Annotations: true})
		if err != nil {
			return err
		}
		var b bytes.Buffer
		if err := png.Encode(&b, im); err != nil {
			return err
		}
		sl := pres.Slides[0]
		if pos > 0 {
			sl = pres.AddSlide(pres.Layouts[4], pos)
		}
		pw, ph := doc.PageSize(n)
		scale := min(w/pw, h/ph)
		x, y := (w-pw*scale)/2, (h-ph*scale)/2
		if _, err := sl.AddPicture(b.Bytes(), fmt.Sprintf("第 %d 页", n+1), dml.Xfrm{
			OffX: int64(x * 12700), OffY: int64(y * 12700), ExtCX: int64(pw * scale * 12700), ExtCY: int64(ph * scale * 12700),
		}); err != nil {
			return err
		}
		if opt.Overlay {
			page, err := doc.Text(ctx, n)
			if err != nil {
				return err
			}
			for _, line := range pageLines(page) {
				sl.AddShape(&pptx.SpShape{Name: "页面文字", Geom: "rect", Xfrm: dml.Xfrm{
					OffX: int64((line.r.Min.X*scale + x) * 12700), OffY: int64((line.r.Min.Y*scale + y) * 12700),
					ExtCX: int64(max(10, (line.r.Max.X-line.r.Min.X)*scale) * 12700), ExtCY: int64(max(10, (line.r.Max.Y-line.r.Min.Y)*scale) * 12700),
				}, Text: &dml.TextBody{Paras: []dml.Para{{Runs: []dml.Run{{Text: line.text, SizeHundredthPt: int((line.r.Max.Y - line.r.Min.Y) * scale * 100)}}}}}})
			}
		}
		reportProgress(opt, pos+1, len(pages))
	}
	return pres.Save(ctx, path)
}

func writeImages(ctx context.Context, doc engine.Doc, path string, pages []int, opt Options) ([]string, error) {
	dpi := opt.DPI
	if dpi == 0 {
		dpi = 150
	}
	if dpi < 72 || dpi > 600 {
		return nil, errors.New("图片分辨率应在 72 到 600 dpi 之间")
	}
	format := strings.ToLower(opt.ImageFormat)
	if format == "" {
		format = strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	}
	if format == "" {
		format = "png"
	}
	var encode func(io.Writer, image.Image) error
	switch format {
	case "png":
		encode = png.Encode
	case "jpg", "jpeg":
		encode = func(w io.Writer, i image.Image) error { return jpeg.Encode(w, i, &jpeg.Options{Quality: 90}) }
	case "tif", "tiff":
		encode = func(w io.Writer, i image.Image) error { return tiff.Encode(w, i, nil) }
	default:
		return nil, errors.New("未知图片格式")
	}
	publish := func(dest string, im image.Image) error {
		return atomicfile.Write(ctx, dest, func(w io.Writer) error { return encode(w, im) })
	}
	scale := float64(dpi) / 72
	var results []string
	var long *image.RGBA
	totalH := 0
	if opt.LongImage {
		width, height := 0, 0
		for _, n := range pages {
			w, h := doc.PageSize(n)
			width = max(width, int(math.Round(w*scale)))
			height += int(math.Round(h * scale))
		}
		if width <= 0 || height <= 0 || width > 70_000_000/height {
			return nil, errors.New("长图超过支持的尺寸")
		}
		long = image.NewRGBA(image.Rect(0, 0, width, height))
	}
	var staged []func() error
	for i, n := range pages {
		w, h := doc.PageSize(n)
		pixels := image.Pt(int(math.Round(w*scale)), int(math.Round(h*scale)))
		im, err := doc.Render(ctx, n, scale, engine.RenderOpt{Annotations: true, PixelSize: pixels})
		if err != nil {
			return nil, err
		}
		if im.Bounds().Size() != pixels {
			return nil, fmt.Errorf("第 %d 页在所选分辨率下超过图片尺寸上限", n+1)
		}
		if long != nil {
			copyImageRows(long, totalH, im)
			totalH += im.Bounds().Dy()
		} else {
			dest := path
			if len(pages) > 1 {
				ext := filepath.Ext(path)
				dest = fmt.Sprintf("%s-%d%s", strings.TrimSuffix(path, ext), n+1, ext)
			}
			done, cleanup, err := atomicfile.Prepare(ctx, dest, func(w io.Writer) error { return encode(w, im) })
			if err != nil {
				return nil, err
			}
			defer cleanup()
			staged = append(staged, done)
			results = append(results, dest)
		}
		reportProgress(opt, i+1, len(pages))
	}
	if long != nil {
		return []string{path}, publish(path, long)
	}
	for i, done := range staged {
		if err := done(); err != nil {
			return results[:i], err
		}
	}
	return results, nil
}

func copyImageRows(dst *image.RGBA, y int, src *image.RGBA) {
	w := 4 * src.Bounds().Dx()
	for row := range src.Bounds().Dy() {
		copy(dst.Pix[(y+row)*dst.Stride:(y+row)*dst.Stride+w], src.Pix[row*src.Stride:row*src.Stride+w])
	}
}
