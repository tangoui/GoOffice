package ocr

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"onepage-office/internal/core/pdf/engine"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

//go:embed wasm/tesseract.wasm.gz
var tesseractBinary []byte

type Tesseract struct {
	Models Models
}

type ocrRuntime struct {
	runtime wazero.Runtime
	module  wazero.CompiledModule
}

var wasmRuntime = sync.OnceValues(func() (ocrRuntime, error) {
	ctx := context.Background()
	z, err := gzip.NewReader(bytes.NewReader(tesseractBinary))
	if err != nil {
		return ocrRuntime{}, err
	}
	defer z.Close()
	module, err := io.ReadAll(z)
	if err != nil {
		return ocrRuntime{}, err
	}
	r := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithCoreFeatures(api.CoreFeaturesV2|experimental.CoreFeaturesExceptionHandling).
		WithCloseOnContextDone(true).WithMemoryLimitPages(8192))
	if _, err = wasi_snapshot_preview1.Instantiate(ctx, r); err != nil {
		r.Close(ctx)
		return ocrRuntime{}, err
	}
	c, err := r.CompileModule(ctx, module)
	if err != nil {
		r.Close(ctx)
		return ocrRuntime{}, err
	}
	return ocrRuntime{r, c}, nil
})

func (t Tesseract) Recognize(ctx context.Context, im image.Image, language string) ([]engine.TextOverlay, error) {
	if err := t.Models.Check(ctx, language); err != nil {
		return nil, err
	}
	r, err := wasmRuntime()
	if err != nil {
		return nil, fmt.Errorf("加载 OCR 引擎：%w", err)
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "onepage-office-ocr-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	if err := writePGM(ctx, filepath.Join(dir, "page.pgm"), im); err != nil {
		return nil, err
	}
	var output, stderr bytes.Buffer
	fs := wazero.NewFSConfig().WithReadOnlyDirMount(dir, "/input").WithReadOnlyDirMount(t.Models.Dir, "/ocr")
	config := wazero.NewModuleConfig().WithName("").WithFSConfig(fs).WithStdout(&output).WithStderr(&stderr).
		WithArgs("tesseract", "/input/page.pgm", "stdout", "--tessdata-dir", "/ocr", "-l", language, "--dpi", "200", "--psm", "3", "-c", "tessedit_create_tsv=1")
	m, err := r.runtime.InstantiateModule(ctx, r.module, config)
	if m != nil {
		_ = m.Close(context.Background())
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("OCR 识别失败：%w %s", err, strings.TrimSpace(stderr.String()))
	}
	return parseTSV(&output)
}

func writePGM(ctx context.Context, path string, im image.Image) error {
	b := im.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 || b.Dx() > 32_000_000/b.Dy() {
		return errors.New("无效的 OCR 图片尺寸")
	}
	out, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := fmt.Fprintf(out, "P5\n%d %d\n255\n", b.Dx(), b.Dy()); err != nil {
		return err
	}
	row := make([]byte, b.Dx())
	for y := b.Min.Y; y < b.Max.Y; y++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		for x := b.Min.X; x < b.Max.X; x++ {
			row[x-b.Min.X] = color.GrayModel.Convert(im.At(x, y)).(color.Gray).Y
		}
		if _, err := out.Write(row); err != nil {
			return err
		}
	}
	return out.Close()
}

func parseTSV(r io.Reader) ([]engine.TextOverlay, error) {
	scan := bufio.NewScanner(r)
	scan.Buffer(make([]byte, 4096), 1<<20)
	var out []engine.TextOverlay
	var previous string
	for scan.Scan() {
		f := strings.SplitN(scan.Text(), "\t", 12)
		if len(f) != 12 || f[0] != "5" || strings.TrimSpace(f[11]) == "" {
			continue
		}
		x, e1 := strconv.Atoi(f[6])
		y, e2 := strconv.Atoi(f[7])
		w, e3 := strconv.Atoi(f[8])
		h, e4 := strconv.Atoi(f[9])
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil || x < 0 || y < 0 || w <= 0 || h <= 0 {
			continue
		}
		value := strings.TrimSpace(f[11])
		b := engine.Rect{Min: engine.Point{X: float64(x), Y: float64(y)}, Max: engine.Point{X: float64(x + w), Y: float64(y + h)}}
		line := strings.Join(f[1:5], "/")
		if line != previous {
			out = append(out, engine.TextOverlay{Text: value, Bounds: b})
			previous = line
			continue
		}
		last := &out[len(out)-1]
		last.Text += " " + value
		last.Bounds.Min.X = min(last.Bounds.Min.X, b.Min.X)
		last.Bounds.Min.Y = min(last.Bounds.Min.Y, b.Min.Y)
		last.Bounds.Max.X = max(last.Bounds.Max.X, b.Max.X)
		last.Bounds.Max.Y = max(last.Bounds.Max.Y, b.Max.Y)
	}
	return out, scan.Err()
}
