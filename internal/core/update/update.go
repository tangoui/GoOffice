package update

import (
	"errors"
	"net/url"

	"github.com/tangoui/tango/service/updater"

	"onepage-office/internal/core/appinfo"
)

// 更新源：GitHub 最新 Release 里由 CI 签名的 latest.json。
// 私钥在仓库 Secret TANGO_UPDATE_KEY（本机备份 ~/.onepage-release/update.key）。
const (
	ManifestURL = "https://github.com/tangoui/onepage-office/releases/latest/download/latest.json"
	PublicKey   = "Njrh62VHgrKrdDgfU1esuAdI94hLCDcEEKY9OXyaZmU="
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
