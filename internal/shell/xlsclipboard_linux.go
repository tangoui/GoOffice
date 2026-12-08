package shell

import (
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/ebitengine/purego"
)

type xlsGtkTarget struct {
	name        *byte
	flags, info uint32
}

type xlsGtkClipboard struct {
	clipboard  func(uintptr) uintptr
	atom       func(string, int32) uintptr
	set        func(uintptr, *xlsGtkTarget, uint32, uintptr, uintptr, uintptr) int32
	get        func(uintptr, uintptr) uintptr
	length     func(uintptr) int32
	bytes      func(uintptr) unsafe.Pointer
	free       func(uintptr)
	supply     func(uintptr, uintptr, int32, string, int32)
	getHandler uintptr
	tsv, html  string
}

var xlsGtk = sync.OnceValue(func() *xlsGtkClipboard {
	lib, err := purego.Dlopen("libgtk-3.so.0", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return nil
	}
	b := &xlsGtkClipboard{}
	purego.RegisterLibFunc(&b.clipboard, lib, "gtk_clipboard_get")
	purego.RegisterLibFunc(&b.atom, lib, "gdk_atom_intern")
	purego.RegisterLibFunc(&b.set, lib, "gtk_clipboard_set_with_data")
	purego.RegisterLibFunc(&b.get, lib, "gtk_clipboard_wait_for_contents")
	purego.RegisterLibFunc(&b.length, lib, "gtk_selection_data_get_length")
	purego.RegisterLibFunc(&b.bytes, lib, "gtk_selection_data_get_data")
	purego.RegisterLibFunc(&b.free, lib, "gtk_selection_data_free")
	purego.RegisterLibFunc(&b.supply, lib, "gtk_selection_data_set")
	b.getHandler = purego.NewCallback(func(_ uintptr, data uintptr, id uint32, _ uintptr) {
		text, label := b.tsv, "UTF8_STRING"
		if id == 1 {
			text, label = b.html, "text/html"
		}
		b.supply(data, b.atom(label, 0), 8, text, int32(len(text)))
	})
	return b
})

func writeXLSClipboard(tsv, markup string) bool {
	b := xlsGtk()
	if b == nil {
		return false
	}
	clip := b.clipboard(b.atom("CLIPBOARD", 0))
	if clip == 0 {
		return false
	}
	targets := make([]xlsGtkTarget, 0, 3)
	for i, label := range []string{"UTF8_STRING", "text/html", "text/plain;charset=utf-8"} {
		name, _ := syscall.BytePtrFromString(label)
		var info uint32
		if i == 1 {
			info = 1
		}
		targets = append(targets, xlsGtkTarget{name: name, info: info})
	}
	ok := b.set(clip, &targets[0], uint32(len(targets)), b.getHandler, 0, 0) != 0
	if ok {
		b.tsv, b.html = tsv, markup
	}
	runtime.KeepAlive(targets)
	return ok
}

func readXLSClipboard() (string, string, bool) {
	b := xlsGtk()
	if b == nil {
		return "", "", false
	}
	clip := b.clipboard(b.atom("CLIPBOARD", 0))
	if clip == 0 {
		return "", "", false
	}
	get := func(label string) string {
		data := b.get(clip, b.atom(label, 0))
		if data == 0 {
			return ""
		}
		defer b.free(data)
		size, mem := b.length(data), b.bytes(data)
		if size <= 0 || size > 128<<20 || mem == nil {
			return ""
		}
		return strings.TrimRight(string(unsafe.Slice((*byte)(mem), int(size))), "\x00")
	}
	plain := get("UTF8_STRING")
	if plain == "" {
		plain = get("text/plain;charset=utf-8")
	}
	markup := get("text/html")
	return plain, markup, plain != "" || markup != ""
}
