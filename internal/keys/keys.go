package keys

import (
	"runtime"
	"strings"
)

type Platform uint8

const (
	Mac Platform = iota
	Win
)

var windowsModifiers = strings.NewReplacer("⌘", "Ctrl+", "⇧", "Shift+", "⌥", "Alt+")

func Label(spec string, p Platform) string {
	if p == Win {
		return windowsModifiers.Replace(spec)
	}
	return spec
}

func Current() Platform {
	if runtime.GOOS == "darwin" {
		return Mac
	}
	return Win
}
