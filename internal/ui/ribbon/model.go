package ribbon

import (
	"onepage-office/internal/core/i18n"
	"onepage-office/internal/core/kind"
)

type ItemKind uint8

const (
	Big ItemKind = iota
	Small
	Tiny
	Launcher
	Row
	Stack
	Select
	Gallery
	Separator
)

type Item struct {
	Kind                                        ItemKind
	Label, Icon, Action, Pressed, IconColor, ID string
	Dropdown                                    bool
	Width                                       int
	Options                                     []string
	Children                                    []Item
	Gallery                                     []GalleryItem
	More                                        string
}

type GalleryItem struct {
	Label, Value, Preview string
}

type Tab struct {
	Name  string
	Items []Item
}

func For(k kind.Kind) []Tab {
	switch k {
	case kind.PDF:
		return pdf()
	case kind.XLS:
		return xls()
	case kind.DOC:
		return doc()
	case kind.PPT:
		return ppt()
	}
	return nil
}

func Contextual(k kind.Kind, name string) []Item {
	for _, tab := range contextual()[k] {
		if tab.Name == name {
			return tab.Items
		}
	}
	return nil
}

func Actions(k kind.Kind) []string {
	seen := make(map[string]bool)
	var actions []string
	add := func(action string) {
		if action != "" && !seen[action] {
			seen[action] = true
			actions = append(actions, action)
		}
	}
	var walk func([]Item)
	walk = func(items []Item) {
		for _, item := range items {
			add(item.Action)
			add(item.More)
			for _, g := range item.Gallery {
				add(item.Action + ":" + g.Value)
			}
			walk(item.Children)
		}
	}
	for _, tabs := range [][]Tab{For(k), contextual()[k]} {
		for _, tab := range tabs {
			walk(tab.Items)
		}
	}
	return actions
}

func B(label, icon, action string, options ...Item) Item {
	return button(Big, label, icon, action, options)
}

func I(label, icon, action string, options ...Item) Item {
	return button(Small, label, icon, action, options)
}

func T(icon, label, action string, options ...Item) Item {
	return button(Tiny, label, icon, action, options)
}

func button(k ItemKind, label, icon, action string, options []Item) Item {
	var item Item
	if len(options) > 0 {
		item = options[0]
	}
	item.Kind, item.Label, item.Icon, item.Action = k, label, icon, action
	return item
}

func L(action, label string) Item {
	return Item{Kind: Launcher, Action: action, Label: label}
}

func R(items ...Item) Item {
	return Item{Kind: Row, Children: items}
}

func S(items ...Item) Item {
	return Item{Kind: Stack, Children: items}
}

func SEL(id string, width int, options []string, action, label string) Item {
	return Item{Kind: Select, ID: id, Width: width, Options: options, Action: action, Label: label}
}

func GAL(items []GalleryItem, action string) Item {
	return Item{Kind: Gallery, Gallery: items, Action: action}
}

func Sep() Item {
	return Item{Kind: Separator}
}

func clip(items ...Item) []Item {
	return append([]Item{
		B(i18n.T("ribbon.toolbar.paste"), "paste", "", Item{Dropdown: true}),
		S(I(i18n.T("ribbon.toolbar.cut"), "cut", ""), I(i18n.T("ribbon.toolbar.copy"), "copy", ""), I(i18n.T("ribbon.toolbar.formatPainter"), "brush", "brush", Item{Pressed: "brush"})),
	}, items...)
}

// ActionIcons maps every ribbon action (all document kinds, contextual tabs
// included) to the icon its button shows, so other surfaces such as the
// command palette can reuse it. The first icon seen for an action wins.
func ActionIcons() map[string]string {
	out := make(map[string]string)
	var walk func([]Item)
	walk = func(items []Item) {
		for _, item := range items {
			if item.Action != "" && item.Icon != "" {
				if _, ok := out[item.Action]; !ok {
					out[item.Action] = item.Icon
				}
			}
			walk(item.Children)
		}
	}
	for _, k := range []kind.Kind{kind.DOC, kind.XLS, kind.PPT, kind.PDF} {
		for _, tabs := range [][]Tab{For(k), contextual()[k]} {
			for _, tab := range tabs {
				walk(tab.Items)
			}
		}
	}
	return out
}
