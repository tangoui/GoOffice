# Bundled PDFium module

The gzip payload contains the upstream `internal/pdfium_wasm/pdfium.wasm`
from [go-pdfium v1.21.6](https://github.com/klippa-app/go-pdfium/tree/v1.21.6),
byte for byte. The source module is already distributed by OnePage Office as part
of go-pdfium. The upstream repository documents the
[PDFium build](https://github.com/klippa-app/go-pdfium/blob/v1.21.6/README.md)
and carries its [MIT license](https://github.com/klippa-app/go-pdfium/blob/v1.21.6/LICENSE).
PDFium is distributed under its
[BSD license](https://pdfium.googlesource.com/pdfium/+/refs/heads/main/LICENSE).

When upgrading go-pdfium, run from the OnePage Office repository root:

```sh
mod=$(go list -m -f '{{.Dir}}' github.com/klippa-app/go-pdfium)
wasm="$mod/internal/pdfium_wasm/pdfium.wasm"
wc -c "$wasm"
shasum -a 256 "$wasm"
gzip -n -9 -c "$wasm" > internal/core/pdf/engine/wasm/pdfium.wasm.gz
```

Update the source version above and the size and SHA-256 constants in
`pdfium_module.go` to match the new uncompressed WASM.
