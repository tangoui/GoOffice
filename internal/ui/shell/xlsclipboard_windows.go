package shell

import (
	"fmt"
	"runtime"
	"strings"
	"unicode/utf16"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/windows"
)

var (
	xlsWinUser          = windows.NewLazySystemDLL("user32.dll")
	xlsWinKernel        = windows.NewLazySystemDLL("kernel32.dll")
	xlsOpenClipboard    = xlsWinUser.NewProc("OpenClipboard")
	xlsCloseClipboard   = xlsWinUser.NewProc("CloseClipboard")
	xlsEmptyClipboard   = xlsWinUser.NewProc("EmptyClipboard")
	xlsRegisterFormat   = xlsWinUser.NewProc("RegisterClipboardFormatW")
	xlsGetClipboardData = xlsWinUser.NewProc("GetClipboardData")
	xlsSetClipboardData = xlsWinUser.NewProc("SetClipboardData")
	xlsGetActiveWindow  = xlsWinUser.NewProc("GetActiveWindow")
	xlsGetDesktopWindow = xlsWinUser.NewProc("GetDesktopWindow")
	xlsGlobalAlloc      = xlsWinKernel.NewProc("GlobalAlloc")
	xlsGlobalFree       = xlsWinKernel.NewProc("GlobalFree")
	xlsGlobalSize       = xlsWinKernel.NewProc("GlobalSize")
	xlsGlobalUnlock     = xlsWinKernel.NewProc("GlobalUnlock")
	xlsLockMemory       = func() func(uintptr) unsafe.Pointer {
		var lock func(uintptr) unsafe.Pointer
		purego.RegisterFunc(&lock, xlsWinKernel.NewProc("GlobalLock").Addr())
		return lock
	}()
)

func xlsHTMLFormat() uintptr {
	name, _ := windows.UTF16PtrFromString("HTML Format")
	n, _, _ := xlsRegisterFormat.Call(uintptr(unsafe.Pointer(name)))
	return n
}

func xlsCFHTML(markup string) string {
	const header = "Version:1.0\r\nStartHTML:%010d\r\nEndHTML:%010d\r\nStartFragment:%010d\r\nEndFragment:%010d\r\n"
	const before = "<html><body><!--StartFragment-->"
	const after = "<!--EndFragment--></body></html>"
	fragment := strings.TrimSuffix(strings.TrimPrefix(markup, "<html><body>"), "</body></html>")
	startHTML := len(fmt.Sprintf(header, 0, 0, 0, 0))
	startFragment := startHTML + len(before)
	endFragment := startFragment + len(fragment)
	return fmt.Sprintf(header, startHTML, endFragment+len(after), startFragment, endFragment) + before + fragment + after
}

func writeXLSClipboard(tsv, markup string) bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	owner, _, _ := xlsGetActiveWindow.Call()
	if owner == 0 {
		owner, _, _ = xlsGetDesktopWindow.Call()
	}
	if ok, _, _ := xlsOpenClipboard.Call(owner); ok == 0 {
		return false
	}
	defer xlsCloseClipboard.Call()
	if ok, _, _ := xlsEmptyClipboard.Call(); ok == 0 {
		return false
	}
	text := append(utf16.Encode([]rune(tsv)), 0)
	if !xlsSetFormat(13, unsafe.Slice((*byte)(unsafe.Pointer(&text[0])), len(text)*2)) {
		return false
	}
	xlsSetFormat(xlsHTMLFormat(), append([]byte(xlsCFHTML(markup)), 0))
	return true
}

func xlsSetFormat(format uintptr, value []byte) bool {
	if format == 0 {
		return false
	}
	mem, _, _ := xlsGlobalAlloc.Call(2, uintptr(len(value)))
	if mem == 0 {
		return false
	}
	if p := xlsLockMemory(mem); p != nil {
		copy(unsafe.Slice((*byte)(p), len(value)), value)
		xlsGlobalUnlock.Call(mem)
		if result, _, _ := xlsSetClipboardData.Call(format, mem); result != 0 {
			return true
		}
	}
	xlsGlobalFree.Call(mem)
	return false
}

func readXLSClipboard() (string, string, bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if ok, _, _ := xlsOpenClipboard.Call(0); ok == 0 {
		return "", "", false
	}
	defer xlsCloseClipboard.Call()
	var tsv, markup string
	xlsGetFormat(13, func(p unsafe.Pointer, n int) {
		tsv = windows.UTF16ToString(unsafe.Slice((*uint16)(p), n/2))
	})
	xlsGetFormat(xlsHTMLFormat(), func(p unsafe.Pointer, n int) {
		markup = strings.TrimRight(string(unsafe.Slice((*byte)(p), n)), "\x00")
	})
	return tsv, markup, true
}

func xlsGetFormat(format uintptr, read func(unsafe.Pointer, int)) {
	if format == 0 {
		return
	}
	mem, _, _ := xlsGetClipboardData.Call(format)
	if mem == 0 {
		return
	}
	size, _, _ := xlsGlobalSize.Call(mem)
	if size == 0 || size > 128<<20 {
		return
	}
	if p := xlsLockMemory(mem); p != nil {
		defer xlsGlobalUnlock.Call(mem)
		read(p, int(size))
	}
}
