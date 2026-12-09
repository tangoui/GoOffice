// Package fontfallback selects document font families by writing system and OS.
package fontfallback

import (
	"slices"
	"strings"
	"unicode"
)

type Script uint8

const (
	Western Script = iota
	Chinese
	TraditionalChinese
	Japanese
	Korean
)

func (s Script) Language() string {
	return [...]string{"", "zh-Hans", "zh-Hant", "ja", "ko"}[s]
}

func EastAsian(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Bopomofo) ||
		r >= 0x3000 && r <= 0x303f || r >= 0xff01 && r <= 0xffef
}

// ScriptFor uses kana, hangul, and bopomofo to disambiguate Han-only runs when
// possible. An explicit East Asian family also gives a hint for Han-only text.
func ScriptFor(runes []rune, family string) Script {
	han := false
	for _, r := range runes {
		switch {
		case unicode.In(r, unicode.Hiragana, unicode.Katakana) || r >= 0xff66 && r <= 0xff9f:
			return Japanese
		case unicode.In(r, unicode.Hangul):
			return Korean
		case unicode.In(r, unicode.Bopomofo):
			return TraditionalChinese
		default:
			han = han || EastAsian(r)
		}
	}
	if !han {
		return Western
	}
	name := strings.ToLower(Canonical(family))
	switch {
	case contains(name, "hiragino", "gothic jp", "cjk jp", "serif jp", "sans jp", "yu gothic", "yu mincho", "ms gothic", "ms mincho", "meiryo"):
		return Japanese
	case contains(name, "malgun", "hangul", "apple sd gothic", "batang", "gulim", "cjk kr", "serif kr", "sans kr"):
		return Korean
	case contains(name, "pingfang tc", "mingliu", "jhenghei", "songti tc", "cjk tc", "serif tc", "sans tc"):
		return TraditionalChinese
	}
	return Chinese
}

func Canonical(family string) string {
	name := strings.Trim(strings.TrimSpace(family), "\"'")
	switch strings.ToLower(name) {
	case "微软雅黑", "微軟雅黑", "microsoft yahei":
		return "Microsoft YaHei"
	case "微软雅黑 light", "microsoft yahei light":
		return "Microsoft YaHei Light"
	case "楷体", "楷體", "楷体_gb2312", "楷體_gb2312", "kaiti", "kaiti_gb2312":
		return "KaiTi"
	case "仿宋", "仿宋_gb2312", "fangsong", "fangsong_gb2312":
		return "FangSong"
	case "黑体", "黑體", "simhei":
		return "SimHei"
	case "宋体":
		return "SimSun"
	case "苹方", "苹方-简":
		return "PingFang SC"
	case "游ゴシック":
		return "Yu Gothic"
	case "游明朝":
		return "Yu Mincho"
	case "맑은 고딕":
		return "Malgun Gothic"
	default:
		return name
	}
}

// Equivalents returns platform fonts used for the same document family.
func Equivalents(os, family string) []string {
	switch family {
	case "KaiTi":
		switch os {
		case "darwin":
			return []string{"Kaiti SC", "STKaiti"}
		case "linux":
			return []string{"AR PL UKai CN", "AR PL UKai", "AR PL KaitiM GB", "Noto Serif CJK SC", "Noto Serif SC"}
		}
	case "FangSong":
		switch os {
		case "darwin":
			return []string{"STFangsong", "Songti SC"}
		case "linux":
			return []string{"FandolFang", "Noto Serif CJK SC", "Noto Serif SC"}
		}
	case "SimHei":
		switch os {
		case "darwin":
			return []string{"Heiti SC", "STHeiti", "PingFang SC"}
		case "windows":
			return []string{"Microsoft YaHei"}
		case "linux":
			return []string{"WenQuanYi Zen Hei", "Noto Sans CJK SC", "Noto Sans SC"}
		}
	case "Microsoft YaHei", "Microsoft YaHei Light":
		switch os {
		case "darwin":
			return []string{"PingFang SC", "Heiti SC"}
		case "windows":
			if family == "Microsoft YaHei Light" {
				return []string{"Microsoft YaHei"}
			}
		case "linux":
			return []string{"Noto Sans CJK SC", "Noto Sans SC", "WenQuanYi Micro Hei"}
		}
	case "SimSun":
		switch os {
		case "darwin":
			return []string{"Songti SC", "STSong"}
		case "linux":
			return []string{"AR PL SungtiL GB", "Noto Serif CJK SC", "Noto Serif SC"}
		}
	}
	return nil
}

type pair struct{ sans, serif string }

var cjk = map[string][5]pair{
	"windows": {
		Chinese:            {"Microsoft YaHei", "SimSun"},
		TraditionalChinese: {"Microsoft JhengHei", "PMingLiU"},
		Japanese:           {"Yu Gothic", "Yu Mincho"},
		Korean:             {"Malgun Gothic", "Batang"},
	},
	"darwin": {
		Chinese:            {"PingFang SC", "Songti SC"},
		TraditionalChinese: {"PingFang TC", "Songti TC"},
		Japanese:           {"Hiragino Sans", "Hiragino Mincho ProN"},
		Korean:             {"Apple SD Gothic Neo", "AppleMyungjo"},
	},
	"linux": {
		Chinese:            {"Noto Sans CJK SC", "Noto Serif CJK SC"},
		TraditionalChinese: {"Noto Sans CJK TC", "Noto Serif CJK TC"},
		Japanese:           {"Noto Sans CJK JP", "Noto Serif CJK JP"},
		Korean:             {"Noto Sans CJK KR", "Noto Serif CJK KR"},
	},
}

// Preferred excludes the requested face. It returns named replacements in
// priority order, using the family class where it can be inferred from a name.
func Preferred(os, family string, script Script, defaultSerif bool) []string {
	name := strings.ToLower(Canonical(family))
	serif := defaultSerif
	switch {
	case contains(name, "sans", "gothic", "hei", "黑", "yahei", "pingfang", "arial", "calibri", "aptos", "helvetica", "segoe", "tahoma", "verdana"):
		serif = false
	case contains(name, "serif", "times", "georgia", "garamond", "cambria", "mincho", "mingliu", "simsun", "song", "宋", "kaiti", "楷", "myeongjo", "myungjo", "batang"):
		serif = true
	}
	var candidates []string
	if script != Western {
		for _, system := range []string{os, "linux"} {
			p := cjk[system][script]
			if p.sans != "" {
				if serif {
					candidates = append(candidates, p.serif, p.sans)
				} else {
					candidates = append(candidates, p.sans, p.serif)
				}
			}
		}
	}
	if script == Western && contains(name, "mono", "courier", "consolas", "menlo") {
		candidates = append(candidates, "Consolas", "Menlo", "Liberation Mono", "DejaVu Sans Mono")
	}
	if serif {
		candidates = append(candidates, "Times New Roman", "Liberation Serif", "Noto Serif", "DejaVu Serif")
	}
	candidates = append(candidates, "Arial", "Segoe UI", "Helvetica", "Liberation Sans", "Noto Sans", "DejaVu Sans")
	return slices.Compact(candidates)
}

func contains(name string, tokens ...string) bool {
	return slices.ContainsFunc(tokens, func(token string) bool { return strings.Contains(name, token) })
}
