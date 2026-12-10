package pptmedia

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

type Bundle struct {
	FFmpeg string
	LibMPV string
}

func Installed() (Bundle, error) {
	exe, err := os.Executable()
	if err != nil {
		return Bundle{}, err
	}
	// Installed Linux launchers can expose a symlink under /usr/bin.
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return bundleAt(runtime.GOOS, exe), nil
}

func bundleAt(platform, executable string) Bundle {
	dir := filepath.Dir(executable)
	switch platform {
	case "darwin":
		return Bundle{
			FFmpeg: filepath.Join(dir, "..", "Helpers", "ffmpeg"),
			LibMPV: filepath.Join(dir, "..", "Frameworks", "libmpv.2.dylib"),
		}
	case "windows":
		return Bundle{FFmpeg: filepath.Join(dir, "ffmpeg.exe"), LibMPV: filepath.Join(dir, "libmpv-2.dll")}
	default:
		return Bundle{FFmpeg: filepath.Join(dir, "ffmpeg"), LibMPV: filepath.Join(dir, "libmpv.so.2")}
	}
}

func requireComponent(path, label string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("找不到 OnePage Office 内置%s", label)
	}
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		return fmt.Errorf("找不到 OnePage Office 内置%s（%s）", label, path)
	}
	return nil
}

func (b Bundle) CheckPlayback() error { return requireComponent(b.LibMPV, "播放组件") }
