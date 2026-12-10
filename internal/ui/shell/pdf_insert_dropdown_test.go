package shell

import (
	"testing"

	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"

	"onepage-office/internal/core/i18n"
)

func TestPDFInsertDropdowns(t *testing.T) {
	s := openPDFParityFixture(t)
	d := driverFor(s)
	click(t, d, a11y.RoleTab, "插入")
	for _, menu := range []struct {
		title string
		items []string
	}{
		{"页码", []string{"添加页码", "更新页码", "删除页码"}},
		{"添加图片", []string{"插入本地图片"}},
		{"插入表格", []string{"插入表格"}},
		{"签名", []string{"新建签名"}},
	} {
		click(t, d, a11y.RoleButton, i18n.T("ribbon.label.options", "label", menu.title))
		assertPDFMenuOrder(t, d, menu.items...)
		d.Key(input.KeyEscape, 0)
		d.Settle()
	}
	click(t, d, a11y.RoleButton, i18n.T("ribbon.label.options", "label", "签名"))
	click(t, d, a11y.RoleMenuItem, "新建签名")
	if !s.activePDF().signature.open {
		t.Fatal("new signature dialog did not open")
	}
}
