package update

import (
	"errors"
	"net/url"

	"github.com/tangoui/tango/service/updater"

	"gooffice/internal/core/appinfo"
)

// Set by the release configuration once the public update feed exists.
const (
	ManifestURL = "https://updates.example.invalid/gooffice/latest.json"
	PublicKey   = ""
)

func NewSource(manifestURL, publicKey, stateDir string) (*updater.Updater, error) {
	if manifestURL == "" || publicKey == "" {
		return nil, errors.New("更新源尚未配置")
	}
	u, err := url.Parse(manifestURL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return nil, errors.New("更新源必须使用 HTTPS")
	}
	return &updater.Updater{
		ManifestURL: manifestURL, PublicKey: publicKey, StateDir: stateDir,
		AppID: appinfo.ID, Version: appinfo.Version, RequireExpiry: true,
	}, nil
}

func CanInstall(format, platform, appImage string) bool {
	switch platform {
	case "darwin":
		return format == updater.FormatApp
	case "windows":
		return format == updater.FormatExe || format == updater.FormatNSIS
	case "linux":
		return format == updater.FormatAppImage && appImage != ""
	default:
		return false
	}
}
