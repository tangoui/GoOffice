package fontfallback

import "testing"

func TestFontFallbackCJKPerOS(t *testing.T) {
	for _, test := range []struct {
		os     string
		script Script
		font   string
		want   string
	}{
		{"windows", Chinese, "缺失宋体", "SimSun"},
		{"windows", Chinese, "缺失黑体", "Microsoft YaHei"},
		{"windows", Japanese, "Missing Gothic", "Yu Gothic"},
		{"windows", Korean, "Missing Gothic", "Malgun Gothic"},
		{"darwin", Chinese, "", "PingFang SC"},
		{"darwin", Japanese, "", "Hiragino Sans"},
		{"darwin", Korean, "", "Apple SD Gothic Neo"},
		{"linux", Chinese, "Missing Serif", "Noto Serif CJK SC"},
		{"linux", Japanese, "", "Noto Sans CJK JP"},
		{"linux", Korean, "", "Noto Sans CJK KR"},
	} {
		if got := Preferred(test.os, test.font, test.script, false)[0]; got != test.want {
			t.Errorf("%s script %v font %q: got %q, want %q", test.os, test.script, test.font, got, test.want)
		}
	}
	if got := ScriptFor([]rune("漢字かな"), ""); got != Japanese {
		t.Errorf("Japanese text: %v", got)
	}
	if got := ScriptFor([]rune("漢字한글"), ""); got != Korean {
		t.Errorf("Korean text: %v", got)
	}
	if got := ScriptFor([]rune("漢字"), "Yu Gothic"); got != Japanese {
		t.Errorf("Han text in Japanese family: %v", got)
	}
}
