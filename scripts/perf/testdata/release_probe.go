// This file is added to package main only by the release benchmark overlay.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/tangoui/tango"
	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/uihost"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/pdf/ocr"
	"onepage-office/internal/perfmeasure"
	"onepage-office/internal/ui/command"
	"onepage-office/internal/ui/shell"
)

type releaseSample struct {
	Entry, Presented, Content time.Time
	Renderer                  string
	Phases                    map[string]time.Duration
	HeapBytes                 uint64
	Process                   perfmeasure.Process
}

func init() {
	if os.Getenv("ONEPAGE_STARTUP_SAMPLE") != "1" {
		return
	}
	sample := releaseSample{Entry: time.Now(), Phases: make(map[string]time.Duration)}
	switch feature := os.Getenv("ONEPAGE_RELEASE_FEATURE"); feature {
	case "pdf", "font", "ocr":
		fixtures := os.Getenv("ONEPAGE_RELEASE_FIXTURES")
		finishReleaseSample(sample, releaseFeature(&sample, feature, fixtures))
	case "":
		startupSurfaceKind = tango.KindPanel
		startupFirstPresent = func(p uihost.FirstPresent) { sample.Presented = p.ReturnedAt }
		startupReadyHook = func(app *tango.App, surface *tango.Surface, r *ui.Runner, _ *shell.Shell, _ *command.Registry) {
			go func() {
				tick := time.NewTicker(12 * time.Millisecond)
				defer tick.Stop()
				for range tick.C {
					app.Post(func() {
						if runtime.GOOS != "linux" && surface.IsFocused() {
							finishReleaseSample(sample, fmt.Errorf("benchmark window took focus"))
						}
						if err := r.Frame(); err != nil {
							finishReleaseSample(sample, err)
						}
						if !sample.Presented.IsZero() {
							sample.Content = time.Now()
							sample.Renderer = uihost.Renderer(r)
							finishReleaseSample(sample, nil)
						}
					})
				}
			}()
		}
	default:
		finishReleaseSample(sample, fmt.Errorf("unknown feature %q", feature))
	}
}

func finishReleaseSample(sample releaseSample, err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	sample.HeapBytes = m.HeapAlloc
	sample.Process, err = perfmeasure.ReadProcess()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	data, err := json.Marshal(sample)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("ONEPAGE_STARTUP_SAMPLE " + string(data))
	os.Exit(0)
}

func releaseFeature(sample *releaseSample, feature, dir string) error {
	ctx := context.Background()
	if feature == "ocr" {
		f, err := opentype.Parse(goregular.TTF)
		if err != nil {
			return err
		}
		face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 45, DPI: 72, Hinting: font.HintingFull})
		if err != nil {
			return err
		}
		defer face.Close()
		im := image.NewRGBA(image.Rect(0, 0, 800, 180))
		draw.Draw(im, im.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
		d := font.Drawer{Dst: im, Src: image.NewUniform(color.Black), Face: face, Dot: fixed.P(40, 90)}
		d.DrawString("OnePage Office budget report")
		start := time.Now()
		lines, err := (ocr.Tesseract{Models: ocr.NewModels(filepath.Join(dir, "models"))}).Recognize(ctx, im, "eng")
		sample.Phases["ocr_first_recognize"] = time.Since(start)
		if err != nil {
			return err
		}
		var words []string
		for _, line := range lines {
			words = append(words, line.Text)
		}
		sample.Renderer = strings.Join(words, " ")
		if !strings.Contains(strings.ToLower(sample.Renderer), "budget report") {
			return fmt.Errorf("unexpected OCR text %q", sample.Renderer)
		}
		return nil
	}

	start := time.Now()
	e, err := engine.New(engine.Options{Instances: 1, Interpreter: true})
	sample.Phases["pdf_engine_new"] = time.Since(start)
	if err != nil {
		return err
	}
	doc, err := e.Open(ctx, filepath.Join(dir, "simple.pdf"), "")
	if err != nil {
		return err
	}
	if feature == "font" {
		bounds := engine.Rect{Min: engine.Point{X: 80, Y: 150}, Max: engine.Point{X: 180, Y: 180}}
		ann := engine.Annot{Type: "text", Rect: bounds, Contents: "预算报告", Opacity: 1, Color: color.NRGBA{A: 255}}
		began := time.Now()
		_, err := doc.AddAnnot(ctx, 0, ann)
		sample.Phases["font_first_cjk_annotation"] = time.Since(began)
		if err != nil {
			return err
		}
	}
	img, err := doc.Render(ctx, 0, 2, engine.RenderOpt{Annotations: true})
	sample.Phases["pdf_first_raster"] = time.Since(start)
	if err != nil {
		return err
	}
	sample.Renderer = fmt.Sprintf("%x", sha256.Sum256(img.Pix))
	// Keep the live engine and raster accounted for while measuring memory.
	finishReleaseSample(*sample, nil)
	runtime.KeepAlive(e)
	runtime.KeepAlive(doc)
	runtime.KeepAlive(img)
	return nil
}
