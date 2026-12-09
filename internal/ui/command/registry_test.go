package command

import (
	"slices"
	"strings"
	"testing"
)

func TestRunSplitsArg(t *testing.T) {
	for _, action := range []string{"zoomto:fitw", "zoomto:a:b"} {
		t.Run(action, func(t *testing.T) {
			reg := New()
			var arg string
			reg.Register(Command{ID: "zoomto", Run: func(got string) { arg = got }})
			if err := reg.Run(action); err != nil {
				t.Fatal(err)
			}
			if want := strings.TrimPrefix(action, "zoomto:"); arg != want {
				t.Errorf("zoomto received %q, want %q", arg, want)
			}
		})
	}
}

func TestRunUnknown(t *testing.T) {
	if err := New().Run("unknown:test"); err == nil || !strings.Contains(err.Error(), "unknown") {
		t.Errorf("Run(unknown:test) error = %v, want unknown command ID", err)
	}
}

func TestStagedCommandDisabled(t *testing.T) {
	reg := New()
	called := false
	reg.Register(Command{ID: "fmt", Stage: "M2", Run: func(string) { called = true }})
	if enabled, _, stage := reg.State("fmt"); enabled || stage != "M2" {
		t.Errorf("State(fmt) = enabled %v, stage %q", enabled, stage)
	}
	if err := reg.Run("fmt"); err == nil || called {
		t.Errorf("Run(fmt) returned %v, called = %v", err, called)
	}
}

func TestSearchOrder(t *testing.T) {
	reg := New()
	reg.Register(Command{ID: "settings", Label: "设置", Keywords: "打印 PRINT"})
	reg.Register(Command{ID: "print", Label: "打印 Print"})
	reg.Register(Command{ID: "open", Label: "打开"})
	for _, query := range []string{"打印", "pRiNt"} {
		var ids []string
		for _, c := range reg.Search(query) {
			ids = append(ids, c.ID)
		}
		if want := []string{"print", "settings"}; !slices.Equal(ids, want) {
			t.Errorf("Search(%q) = %v, want %v", query, ids, want)
		}
	}
}

func TestRegisterDuplicatePanics(t *testing.T) {
	reg := New()
	reg.Register(Command{ID: "open"})
	defer func() {
		if recover() == nil {
			t.Error("registering open twice did not panic")
		}
	}()
	reg.Register(Command{ID: "open"})
}
