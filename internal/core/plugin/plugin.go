// Package plugin reads locally installed plugin manifests and scripts.
package plugin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"onepage-office/internal/core/kind"
)

type Invocation struct {
	PluginID string
	ButtonID string
	Script   string
}

type Button struct {
	ID        string            `json:"id"`
	Labels    map[string]string `json:"label"`
	Documents []string          `json:"documents"`
}

type Plugin struct {
	ID      string   `json:"id"`
	Script  string   `json:"script"`
	Buttons []Button `json:"buttons"`
	source  string
}

func (b Button) Label(locale string) string {
	if label := b.Labels[locale]; label != "" {
		return label
	}
	return b.Labels["en"]
}

func (b Button) AppliesTo(k kind.Kind) bool {
	switch k {
	case kind.DOC, kind.XLS, kind.PPT:
		return len(b.Documents) == 0 || slices.Contains(b.Documents, strings.ToLower(k.Badge()))
	}
	return false
}

func (p Plugin) Invoke(b Button) Invocation {
	return Invocation{PluginID: p.ID, ButtonID: b.ID, Script: p.source}
}

var idPrefix = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)

func Load(directory string) ([]Plugin, error) {
	entries, err := os.ReadDir(directory)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Plugin
	var loadErr error
	seen := make(map[string]bool)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		p, err := loadOne(filepath.Join(directory, entry.Name()))
		if err != nil || seen[p.ID] {
			if err == nil {
				err = errors.New("duplicate plugin ID")
			}
			loadErr = errors.Join(loadErr, fmt.Errorf("%s: %w", entry.Name(), err))
			continue
		}
		seen[p.ID] = true
		out = append(out, p)
	}
	return out, loadErr
}

func loadOne(directory string) (Plugin, error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return Plugin{}, err
	}
	defer root.Close()
	data, err := read(root, "manifest.json", 64<<10)
	if err != nil {
		return Plugin{}, err
	}
	var p Plugin
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&p); err != nil {
		return Plugin{}, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return Plugin{}, errors.New("invalid trailing manifest data")
	}
	if err := p.validate(); err != nil {
		return Plugin{}, err
	}
	code, err := read(root, p.Script, 1<<20)
	if err != nil {
		return Plugin{}, err
	}
	if !utf8.Valid(code) || len(bytes.TrimSpace(code)) == 0 {
		return Plugin{}, errors.New("empty or invalid UTF-8 script")
	}
	p.source = string(code)
	return p, nil
}

func (p Plugin) validate() error {
	if !idPrefix.MatchString(p.ID) || !filepath.IsLocal(p.Script) || filepath.Ext(p.Script) != ".js" ||
		len(p.Buttons) == 0 || len(p.Buttons) > 32 {
		return errors.New("invalid plugin ID, script path or button count")
	}
	seen := make(map[string]bool)
	for _, b := range p.Buttons {
		if !idPrefix.MatchString(b.ID) || seen[b.ID] || b.Labels["en"] == "" {
			return errors.New("invalid or duplicate button ID, or missing English label")
		}
		seen[b.ID] = true
		for _, lang := range []string{"zh-CN", "zh-TW", "en", "ja", "ko"} {
			label := b.Labels[lang]
			if strings.TrimSpace(label) != label || utf8.RuneCountInString(label) > 80 ||
				strings.ContainsFunc(label, unicode.IsControl) {
				return errors.New("invalid plugin button label")
			}
		}
		for _, doc := range b.Documents {
			if doc != "doc" && doc != "xls" && doc != "ppt" {
				return errors.New("invalid plugin button document type")
			}
		}
	}
	return nil
}

func read(root *os.Root, name string, limit int64) ([]byte, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("plugin file must be regular and within the size limit")
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(data)) > limit {
		return nil, errors.New("plugin file exceeds size limit")
	}
	return data, err
}
