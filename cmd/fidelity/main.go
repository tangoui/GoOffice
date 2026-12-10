// Command fidelity runs the OnePage Office corpus with a separate process per file.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/tetratelabs/wazero"

	"onepage-office/internal/core/fidelity"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/ui/shell"
)

type result struct {
	Path           string    `json:"path"`
	Status         string    `json:"status"`
	Error          string    `json:"error,omitempty"`
	OpenMillis     float64   `json:"open_ms"`
	ElapsedMillis  float64   `json:"elapsed_ms"`
	Pages          int       `json:"pages"`
	Text           string    `json:"text"`
	ReferencePages *int      `json:"reference_pages,omitempty"`
	Similarity     []float64 `json:"similarity,omitempty"`
}

func main() {
	root := flag.String("root", "", "corpus directory")
	manifest := flag.String("manifest", "internal/core/fidelity/corpus.tsv", "corpus manifest TSV")
	references := flag.String("references", "", "directory of optional reference PDFs (<corpus path>.pdf)")
	format := flag.String("format", "", "limit to docx, xlsx, pptx, or pdf")
	timeout := flag.Duration("timeout", 60*time.Second, "maximum time per document")
	worker := flag.String("worker", "", "")
	reference := flag.String("reference", "", "")
	cache := flag.String("worker-cache", "", "")
	flag.Parse()
	if *worker != "" {
		out := inspect(*worker, *reference, *cache)
		if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *root == "" || *timeout <= 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*root, *manifest, *references, *format, *timeout, os.Stdout); err != nil {
		log.Fatal(err)
	}
}

func run(root, manifest, references, format string, timeout time.Duration, out io.Writer) error {
	m, err := os.Open(manifest)
	if err != nil {
		return err
	}
	defer m.Close()
	entries, err := fidelity.ReadManifest(m)
	if err != nil {
		return err
	}
	bin, err := os.Executable()
	if err != nil {
		return err
	}
	cache, err := os.MkdirTemp("", "onepage-office-fidelity-cache-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(cache)
	enc := json.NewEncoder(out)
	count := 0
	for _, e := range entries {
		if format != "" && e.Format() != format {
			continue
		}
		count++
		path := filepath.Join(root, filepath.FromSlash(e.Path))
		ref := ""
		if references != "" {
			candidate := filepath.Join(references, filepath.FromSlash(e.Path)+".pdf")
			if _, err := os.Stat(candidate); !errors.Is(err, os.ErrNotExist) {
				ref = candidate
			}
		}
		rec := result{Path: e.Path, Status: "input_error"}
		if err := checkInput(path, e.SHA256); err != nil {
			rec.Error = err.Error()
		} else {
			rec = runWorker(bin, path, ref, cache, timeout)
			rec.Path = e.Path
		}
		if err := enc.Encode(rec); err != nil {
			return err
		}
	}
	if count == 0 {
		return fmt.Errorf("no entries for format %q", format)
	}
	return nil
}

func checkInput(path, want string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return err
	}
	if hex.EncodeToString(digest.Sum(nil)) != want {
		return fmt.Errorf("SHA-256 mismatch")
	}
	return nil
}

func runWorker(bin, path, ref, cache string, timeout time.Duration) result {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	start := time.Now()
	cmd := exec.CommandContext(ctx, bin, "-worker", path, "-reference", ref, "-worker-cache", cache)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	rec := result{ElapsedMillis: millisSince(start)}
	if ctx.Err() != nil {
		rec.Status, rec.Error = "timeout", ctx.Err().Error()
	} else if err != nil {
		rec.Status, rec.Error = "crash", err.Error()
		if detail := strings.TrimSpace(stderr.String()); detail != "" {
			rec.Error += ": " + detail[:min(len(detail), 4000)]
		}
	} else if err := json.Unmarshal(stdout.Bytes(), &rec); err != nil {
		rec.Status, rec.Error = "worker_error", err.Error()
	}
	return rec
}

func inspect(path, reference, cacheDir string) (rec result) {
	start := time.Now()
	defer func() { rec.ElapsedMillis = millisSince(start) }()
	ctx := context.Background()
	var pdf engine.Engine
	if strings.EqualFold(filepath.Ext(path), ".pdf") || reference != "" {
		opts := engine.Options{Instances: 1}
		if cacheDir != "" {
			cache, err := wazero.NewCompilationCacheWithDir(cacheDir)
			if err != nil {
				rec.Status, rec.Error = "engine_error", err.Error()
				return
			}
			defer cache.Close(ctx)
			opts.CompilationCache = cache
		}
		var err error
		pdf, err = engine.New(opts)
		if err != nil {
			rec.Status, rec.Error = "engine_error", err.Error()
			return
		}
		defer pdf.Close()
	}
	var doc shell.FidelityDocument
	var err error
	if strings.EqualFold(filepath.Ext(path), ".pdf") {
		var handle engine.Doc
		handle, err = pdf.Open(ctx, path, "")
		rec.OpenMillis = millisSince(start)
		if err == nil {
			defer handle.Close()
			doc.Pages = handle.PageCount()
			doc.Render = func(i int) (image.Image, error) { return renderPDF(ctx, handle, i) }
			rec.Status = "text_error"
			doc.Text, err = extractPDF(ctx, handle)
		}
	} else {
		doc, err = shell.InspectFidelity(ctx, path)
		rec.OpenMillis = millisSince(start)
	}
	rec.Pages, rec.Text = doc.Pages, doc.Text
	if err != nil {
		if rec.Status == "" {
			rec.Status = "open_error"
		}
		rec.Error = err.Error()
		return
	}
	rec.Status = "ok"
	if reference != "" {
		if err := comparePDF(ctx, pdf, doc, reference, &rec); err != nil {
			rec.Status, rec.Error = "comparison_error", err.Error()
		}
	}
	return
}

func extractPDF(ctx context.Context, doc engine.Doc) (string, error) {
	var text strings.Builder
	for i := range doc.PageCount() {
		page, err := doc.Text(ctx, i)
		if err != nil {
			return text.String(), fmt.Errorf("page %d: %w", i+1, err)
		}
		text.WriteString(string(page.Runes))
		text.WriteByte('\n')
	}
	return text.String(), nil
}

func renderPDF(ctx context.Context, doc engine.Doc, i int) (image.Image, error) {
	w, h := doc.PageSize(i)
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("invalid PDF page dimensions")
	}
	return doc.Render(ctx, i, min(2, 1024/max(w, h)), engine.RenderOpt{
		Background: color.NRGBA{R: 255, G: 255, B: 255, A: 255}, MaxPixels: 1024 * 1024,
	})
}

func comparePDF(ctx context.Context, pdf engine.Engine, doc shell.FidelityDocument, path string, rec *result) error {
	ref, err := pdf.Open(ctx, path, "")
	if err != nil {
		return fmt.Errorf("reference: %w", err)
	}
	defer ref.Close()
	n := ref.PageCount()
	rec.ReferencePages = &n
	rec.Similarity = make([]float64, max(doc.Pages, n))
	for i := range min(doc.Pages, n) {
		a, err := doc.Render(i)
		if err != nil {
			return fmt.Errorf("render page %d: %w", i+1, err)
		}
		b, err := renderPDF(ctx, ref, i)
		if err != nil {
			return fmt.Errorf("render reference page %d: %w", i+1, err)
		}
		rec.Similarity[i] = fidelity.PageSimilarity(a, b)
	}
	return nil
}

func millisSince(t time.Time) float64 { return float64(time.Since(t)) / float64(time.Millisecond) }
