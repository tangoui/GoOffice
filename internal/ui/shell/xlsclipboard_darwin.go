package shell

import (
	"github.com/ebitengine/purego/objc"
)

func xlsNSString(value string) objc.ID {
	return objc.Send[objc.ID](objc.ID(objc.GetClass("NSString")), objc.RegisterName("stringWithUTF8String:"), value)
}

func xlsPasteboard() objc.ID {
	return objc.Send[objc.ID](objc.ID(objc.GetClass("NSPasteboard")), objc.RegisterName("generalPasteboard"))
}

func writeXLSClipboard(tsv, markup string) bool {
	board := xlsPasteboard()
	if board == 0 {
		return false
	}
	objc.Send[int64](board, objc.RegisterName("clearContents"))
	set := objc.RegisterName("setString:forType:")
	ok := objc.Send[bool](board, set, xlsNSString(tsv), xlsNSString("public.utf8-plain-text"))
	objc.Send[bool](board, set, xlsNSString(markup), xlsNSString("public.html"))
	return ok
}

func readXLSClipboard() (string, string, bool) {
	board := xlsPasteboard()
	if board == 0 {
		return "", "", false
	}
	get := func(typ string) string {
		value := objc.Send[objc.ID](board, objc.RegisterName("stringForType:"), xlsNSString(typ))
		if value == 0 {
			return ""
		}
		return objc.Send[string](value, objc.RegisterName("UTF8String"))
	}
	return get("public.utf8-plain-text"), get("public.html"), true
}
