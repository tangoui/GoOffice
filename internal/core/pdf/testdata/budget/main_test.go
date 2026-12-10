package main

import (
	"testing"

	"onepage-office/internal/core/pdf/engine"
)

func TestFixtureMatchAcrossLines(t *testing.T) {
	page := engine.PageText{Runes: []rune("现金流，预计全年净增 1.2\n亿元。")}
	first, last, ok := fixtureTextRange(page, "预计全年净增 1.2 亿元")
	if !ok || string(page.Runes[first:last]) != "预计全年净增 1.2\n亿元" {
		t.Fatalf("text range %d:%d (%t)", first, last, ok)
	}
}
