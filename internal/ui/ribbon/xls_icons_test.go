package ribbon

import (
	"testing"

	"onepage-office/internal/core/kind"
	"onepage-office/internal/ui/icons"
)

func TestXLSRibbonIcons(t *testing.T) {
	for _, tab := range For(kind.XLS) {
		seen := make(map[string]string)
		var check func([]Item)
		check = func(items []Item) {
			for _, item := range items {
				if item.Icon != "" {
					if !icons.Has(item.Icon) {
						t.Errorf("%s: %q uses unregistered icon %q", tab.Name, item.Label, item.Icon)
					}
					if previous, found := seen[item.Icon]; found {
						t.Errorf("%s: %q and %q share icon %q", tab.Name, previous, item.Label, item.Icon)
					}
					seen[item.Icon] = item.Label
				}
				check(item.Children)
			}
		}
		check(tab.Items)
	}
}
