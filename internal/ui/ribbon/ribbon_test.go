package ribbon

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"testing"

	"gooffice/internal/core/i18n"
	"gooffice/internal/core/kind"
)

type goldenItem struct {
	K        string       `json:"k"`
	L        string       `json:"l"`
	I        string       `json:"i"`
	A        string       `json:"a"`
	P        string       `json:"p"`
	IC       string       `json:"ic"`
	Dropdown int          `json:"dd"`
	Width    int          `json:"w"`
	ID       string       `json:"id"`
	Title    string       `json:"t"`
	Options  []string     `json:"opts"`
	Children []goldenItem `json:"x"`
	Items    [][3]string  `json:"items"`
	More     string       `json:"more"`
}

func TestRibbonMatchesPrototype(t *testing.T) {
	b, err := os.ReadFile("testdata/ribbon_golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		RIB         map[string]json.RawMessage
		RIB_PPT_CTX json.RawMessage
		RIB_DOC_CTX json.RawMessage
	}
	if err := json.Unmarshal(b, &golden); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		k    kind.Kind
	}{
		{"pdf", kind.PDF}, {"xls", kind.XLS}, {"doc", kind.DOC}, {"ppt", kind.PPT},
	} {
		t.Run(tt.name, func(t *testing.T) {
			want := readGoldenTabs(t, golden.RIB[tt.name])
			applyM5CommandBindings(tt.k, want)
			got := For(tt.k)
			if len(want) != len(got) {
				t.Fatalf("tab count = %d, want %d", len(got), len(want))
			}
			for i, tab := range want {
				if i18n.T(got[i].Name) != tab.Name {
					t.Errorf("tab %d = %q, want %q", i+1, i18n.T(got[i].Name), tab.Name)
				}
				compareItems(t, tab.Name, got[i].Items, tab.Items)
			}
		})
	}
	for _, tt := range []struct {
		name string
		k    kind.Kind
		data json.RawMessage
	}{
		{"ppt context", kind.PPT, golden.RIB_PPT_CTX}, {"doc context", kind.DOC, golden.RIB_DOC_CTX},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, tab := range readGoldenTabs(t, tt.data) {
				var items []Item
				for _, candidate := range contextual()[tt.k] {
					if i18n.T(candidate.Name) == tab.Name {
						items = candidate.Items
						break
					}
				}
				compareItems(t, tab.Name, items, tab.Items)
			}
		})
	}
}

// The reference uses demo actions for several controls. Keep comparing every
// visual field and record how those controls are wired in the desktop app.
func applyM5CommandBindings(k kind.Kind, tabs []Tab) {
	var bindings map[string]string
	switch k {
	case kind.XLS:
		bindings = map[string]string{
			"数据透视表": "x:pivot", "数据验证": "x:validation",
			"表格": "x:table", "重复项": "x:duplicates",
			"导入数据": "x:text-import",
			"柱形图":  "x:chart:column", "饼图": "x:chart:pie", "更多图表": "x:chart:more",
		}
	case kind.PPT:
		bindings = map[string]string{
			"节": "p:section", "音频": "p:ins:audio", "视频": "p:ins:video",
			"声音": "p:transsound", "排练计时": "p:rehearse:start", "新建批注": "p:comment", "比较": "p:compare",
		}
	}
	var bind func([]Item)
	bind = func(items []Item) {
		for i := range items {
			if action, ok := bindings[items[i].Label]; ok {
				items[i].Action = action
			}
			bind(items[i].Children)
		}
	}
	for i := range tabs {
		bind(tabs[i].Items)
		if k == kind.XLS && tabs[i].Name == "数据" {
			tabs[i].Items = append(tabs[i].Items, B("模拟分析", "calc", "x:goal-seek", Item{Dropdown: true}))
		}
		if k == kind.XLS && tabs[i].Name == "插入" {
			items := tabs[i].Items
			for j, item := range items {
				if item.Action == "x:chart:more" {
					tabs[i].Items = slices.Insert(items, j+1, B("迷你图", "chart", "x:sparkline"), B("切片器", "filter", "x:slicer"))
					break
				}
			}
		}
		if k == kind.PPT && tabs[i].Name == "放映" {
			items := tabs[i].Items
			controls := &items[len(items)-1]
			controls.Children = append(controls.Children, I("录制旁白", "speaker", "p:record"))
		}
	}
}

func readGoldenTabs(t *testing.T, raw json.RawMessage) []Tab {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		t.Fatalf("invalid prototype tab object: %v, %v", token, err)
	}
	var tabs []Tab
	for decoder.More() {
		name, err := decoder.Token()
		if err != nil {
			t.Fatal(err)
		}
		var items []goldenItem
		if err := decoder.Decode(&items); err != nil {
			t.Fatal(err)
		}
		tabs = append(tabs, Tab{Name: name.(string), Items: decodeGoldenItems(t, items)})
	}
	return tabs
}

func decodeGoldenItems(t *testing.T, raw []goldenItem) []Item {
	t.Helper()
	kinds := map[string]ItemKind{
		"b": Big, "i": Small, "t": Tiny, "launch": Launcher, "r": Row, "s": Stack, "sel": Select, "g": Gallery, "sep": Separator,
	}
	var items []Item
	for _, x := range raw {
		k, ok := kinds[x.K]
		if !ok {
			t.Fatalf("unknown prototype kind %q", x.K)
		}
		i := Item{Kind: k, Label: x.L, Icon: x.I, Action: x.A, Pressed: x.P, IconColor: x.IC,
			Dropdown: x.Dropdown != 0, Width: x.Width, ID: x.ID, Options: x.Options, More: x.More,
			Children: decodeGoldenItems(t, x.Children)}
		if k == Select {
			i.Label = x.Title
		}
		for _, g := range x.Items {
			i.Gallery = append(i.Gallery, GalleryItem{Label: g[0], Value: g[1], Preview: g[2]})
		}
		items = append(items, i)
	}
	return items
}

func compareItems(t *testing.T, where string, got, want []Item) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s item count = %d, want %d", where, len(got), len(want))
	}
	for i := range min(len(got), len(want)) {
		at := fmt.Sprintf("%s item %d", where, i+1)
		a, b := reflect.ValueOf(got[i]), reflect.ValueOf(want[i])
		for j := range a.NumField() {
			field := a.Type().Field(j).Name
			if field != "Children" && !reflect.DeepEqual(a.Field(j).Interface(), b.Field(j).Interface()) {
				t.Errorf("%s %s = %v, want %v", at, field, a.Field(j), b.Field(j))
			}
		}
		compareItems(t, at, got[i].Children, want[i].Children)
	}
}

func TestMain(m *testing.M) {
	i18n.SetLocale("zh-CN")
	os.Exit(m.Run())
}
