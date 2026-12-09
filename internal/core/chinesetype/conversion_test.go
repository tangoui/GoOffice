package chinesetype

import "testing"

func TestS2TPhrases(t *testing.T) {
	for _, test := range []struct{ mode, input, want string }{
		{"s2t", "头发发展", "頭髮發展"},
		{"s2tw", "软件和鼠标", "軟體和滑鼠"},
		{"s2hk", "里面", "裏面"},
		{"tw2s", "軟體和滑鼠", "软件和鼠标"},
	} {
		got, err := Convert(test.mode, test.input)
		if err != nil || got != test.want {
			t.Errorf("%s(%q) = %q, %v; want %q", test.mode, test.input, got, err, test.want)
		}
	}
	if got := Pinyin("银行行走"); got != "yín háng xíng zǒu" {
		t.Errorf("Pinyin = %q", got)
	}
}
