package engine

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"onepage-office/internal/core/pdf/atomicfile"

	pdfium "github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/webassembly"
)

const pdfiumModuleSize = 6_000_059
const pdfiumModuleHash = "f418f31e8d51cbc3619730ceb536ff45edcfd1548c57406c56af3b752d42dada"

//go:embed wasm/pdfium.wasm.gz
var pdfiumModuleGzip []byte

func initPDFium(config webassembly.Config) (pdfium.Pool, error) {
	var dir string
	if cache, err := os.UserCacheDir(); err == nil {
		dir = filepath.Join(cache, "OnePage Office", "pdfium-module")
	}
	module, err := loadPDFiumModule(dir)
	if err != nil {
		return nil, err
	}
	config.WASM = module
	return webassembly.InitWithWASM(config)
}

func loadPDFiumModule(dir string) ([]byte, error) {
	// Bound the read even when the cache file has been replaced.
	buf := make([]byte, pdfiumModuleSize+1)
	valid := func(r io.Reader) bool {
		n, err := io.ReadFull(r, buf)
		return err == io.ErrUnexpectedEOF && n == pdfiumModuleSize &&
			fmt.Sprintf("%x", sha256.Sum256(buf[:n])) == pdfiumModuleHash
	}
	var path string
	if dir != "" {
		path = filepath.Join(dir, pdfiumModuleHash+".wasm")
		if f, err := os.Open(path); err == nil {
			ok := valid(f)
			f.Close()
			if ok {
				return buf[:pdfiumModuleSize], nil
			}
		}
	}
	z, err := gzip.NewReader(bytes.NewReader(pdfiumModuleGzip))
	if err != nil {
		return nil, fmt.Errorf("open bundled PDFium module: %w", err)
	}
	defer z.Close()
	if !valid(z) {
		return nil, fmt.Errorf("bundled PDFium module does not match %s", pdfiumModuleHash)
	}
	module := buf[:pdfiumModuleSize]
	if path != "" && os.MkdirAll(dir, 0700) == nil {
		// Cache failures must leave the embedded offline engine usable.
		_ = atomicfile.Write(context.Background(), path, func(w io.Writer) error {
			_, err := w.Write(module)
			return err
		})
	}
	return module, nil
}
