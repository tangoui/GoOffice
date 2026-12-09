# OCR WebAssembly binary

The application embeds Tesseract 5.5.2 and Leptonica 1.87.0 built for WASI Preview 1 with wasi-sdk 34.0. Tesseract takes a temporary grayscale PGM and writes tab-separated text coordinates. Language models come from the separate tessdata_fast 4.1.0 distribution. The application downloads and verifies each model on first use.

Build static Leptonica with the wasi-sdk Preview 1 toolchain. Disable Zlib, PNG, GIF, JPEG, TIFF, WebP and OpenJPEG. Add `-D_WASI_EMULATED_PROCESS_CLOCKS -D_DEFAULT_SOURCE` to the C flags. In `src/utils2.c`, return an error for temporary-file creation and shell execution when `__wasi__` is defined. Neither operation is used during OCR.

Configure Tesseract with the same toolchain and add the Leptonica installation directory to `CMAKE_PREFIX_PATH`. Use `GRAPHICS_DISABLED=ON`, `DISABLE_TIFF=ON`, `DISABLE_ARCHIVE=ON`, `DISABLE_CURL=ON`, `LEPT_TIFF_RESULT=1` and `BUILD_TRAINING_TOOLS=OFF`. Keep the default legacy engine source enabled for compilation. The bundled model distribution uses the LSTM engine. In `src/viewer/svutil.cpp`, move the `GRAPHICS_DISABLED` guard ahead of the socket and process headers. In `src/arch/simddetect.cpp`, include `<cstdlib>`.

Set C++ flags to `-D_WASI_EMULATED_PROCESS_CLOCKS -D_WASI_EMULATED_GETPID -D_WASI_EMULATED_SIGNAL -D_DEFAULT_SOURCE -fwasm-exceptions`. Link the three corresponding WASI emulation libraries and `libunwind`. Set the stack size to 1048576 bytes.

Use Binaryen 125 to translate to the exception instructions supported by wazero.

```sh
wasm-opt tesseract --enable-exception-handling --translate-to-exnref --all-features --strip-debug -o tesseract.wasm
gzip -n -9 tesseract.wasm
```
