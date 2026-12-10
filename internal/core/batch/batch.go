// Package batch applies PDF operations to a sequence of local files.
package batch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	convert "onepage-office/internal/core/convert/pdf"
	"onepage-office/internal/core/pdf/atomicfile"
	"onepage-office/internal/core/pdf/engine"
	"onepage-office/internal/core/pdf/ops"
)

type Operation string

const (
	Convert   Operation = "convert"
	Watermark Operation = "watermark"
	Compress  Operation = "compress"
	Encrypt   Operation = "encrypt"
	Merge     Operation = "merge"
)

type Request struct {
	Inputs    []string
	OutputDir string
	Operation Operation
	Format    convert.Format
	Watermark string
	Password  string
}

type Progress struct {
	Done, Total int
	Path        string
}

type Failure struct {
	Path string
	Err  error
}

type Report struct {
	OutputDir string
	Outputs   []string
	Failures  []Failure
	Canceled  bool
}

// FolderInputs returns PDFs directly within folder, in filename order.
func FolderInputs(folder string) ([]string, error) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && strings.EqualFold(filepath.Ext(entry.Name()), ".pdf") {
			paths = append(paths, filepath.Join(folder, entry.Name()))
		}
	}
	return paths, nil
}

// Run publishes complete files in a dedicated directory under req.OutputDir.
// Cancellation preserves outputs already published and stops further processing.
func Run(ctx context.Context, eng engine.Engine, req Request, progress func(Progress)) (Report, error) {
	var result Report
	ext, err := validateRequest(eng, req)
	if err != nil {
		return result, err
	}
	if ctx.Err() != nil {
		result.Canceled = true
		return result, nil
	}
	directory, err := os.MkdirTemp(req.OutputDir, "OnePage Office-")
	if err != nil {
		return result, err
	}
	result.OutputDir = directory
	var mergeInputs []string
	for i, source := range req.Inputs {
		if ctx.Err() != nil {
			break
		}
		name := strings.TrimSuffix(filepath.Base(source), filepath.Ext(source))
		target := filepath.Join(directory, fmt.Sprintf("%03d-%s%s", i+1, name, ext))
		if req.Operation == Merge {
			err = ops.Validate(ctx, source)
			if err == nil {
				mergeInputs = append(mergeInputs, source)
			}
		} else {
			err = apply(ctx, eng, req, source, target)
			if err == nil {
				result.Outputs = append(result.Outputs, target)
			}
		}
		if ctx.Err() != nil {
			break
		}
		if err != nil {
			result.Failures = append(result.Failures, Failure{source, err})
		}
		if progress != nil {
			progress(Progress{i + 1, len(req.Inputs), source})
		}
	}
	if len(mergeInputs) > 0 && ctx.Err() == nil {
		target := filepath.Join(directory, "merged.pdf")
		err = ops.Merge(ctx, target, mergeInputs...)
		if err == nil {
			result.Outputs = append(result.Outputs, target)
		} else if ctx.Err() == nil {
			for _, path := range mergeInputs {
				result.Failures = append(result.Failures, Failure{path, err})
			}
		}
	}
	result.Canceled = ctx.Err() != nil
	if len(result.Outputs) == 0 {
		// The path was created for this run and only empty directories are removed.
		if os.Remove(directory) == nil {
			result.OutputDir = ""
		}
	}
	return result, nil
}

func validateRequest(eng engine.Engine, req Request) (string, error) {
	if len(req.Inputs) == 0 || req.OutputDir == "" {
		return "", errors.New("batch: input files and an output directory are required")
	}
	switch req.Operation {
	case Compress, Encrypt, Merge, Watermark:
		if req.Operation == Watermark && (eng == nil || strings.TrimSpace(req.Watermark) == "") ||
			req.Operation == Encrypt && req.Password == "" {
			return "", errors.New("batch: missing watermark or encryption password")
		}
		return ".pdf", nil
	case Convert:
		if eng == nil {
			return "", errors.New("batch: PDF engine unavailable")
		}
		switch req.Format {
		case convert.Word:
			return ".docx", nil
		case convert.Excel:
			return ".xlsx", nil
		case convert.PowerPoint:
			return ".pptx", nil
		case convert.Text:
			return ".txt", nil
		}
	}
	return "", errors.New("batch: unsupported operation or conversion format")
}

func apply(ctx context.Context, eng engine.Engine, req Request, source, target string) error {
	switch req.Operation {
	case Compress:
		_, _, err := ops.CompressImages(ctx, source, target, ops.Balanced)
		return err
	case Encrypt:
		return ops.ProtectPDF(ctx, source, target, "", "", req.Password, req.Password, ops.UnrestrictedPDF)
	}
	doc, err := eng.Open(ctx, source, "")
	if err != nil {
		return err
	}
	defer doc.Close()
	if req.Operation == Convert {
		_, err := convert.Convert(ctx, doc, target, convert.Options{Kind: req.Format})
		return err
	}
	data, err := engine.SetPDFWatermark(ctx, doc, engine.Watermark{Text: req.Watermark, Color: [3]uint8{128, 128, 128}, Diagonal: true})
	if err != nil {
		return err
	}
	return atomicfile.Write(ctx, target, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}
