package ribbon

import "gooffice/internal/core/i18n"

var pdf = i18n.ByLocale(func() []Tab {
	return []Tab{
		{Name: "ribbon.tab.home", Items: []Item{
			B(i18n.T("ribbon.toolbar.select"), "select", "tool:select", Item{Pressed: "tool:select"}),
			B(i18n.T("ribbon.toolbar.handTool"), "hand", "tool:hand", Item{Pressed: "tool:hand"}),
			Sep(),
			B(i18n.T("ribbon.toolbar.highlight2"), "hl", "tool:hl", Item{Pressed: "tool:hl"}),
			S(
				I(i18n.T("ribbon.toolbar.underline"), "ul", "tool:ul", Item{Pressed: "tool:ul"}),
				I(i18n.T("ribbon.toolbar.strikethrough"), "strike", "tool:st", Item{Pressed: "tool:st"}),
				I(i18n.T("ribbon.toolbar.stickyNote"), "note", "tool:note", Item{Pressed: "tool:note"}),
			),
			S(
				I(i18n.T("ribbon.toolbar.textBox"), "textbox", "tool:text", Item{Pressed: "tool:text"}),
				I(i18n.T("ribbon.toolbar.pen"), "pen", "tool:pen", Item{Pressed: "tool:pen"}),
				I(i18n.T("ribbon.toolbar.shapes"), "shape", "", Item{Dropdown: true}),
			),
			Sep(),
			B(i18n.T("ribbon.toolbar.signature"), "sign", "sign", Item{IconColor: "var(--accent)"}),
			B(i18n.T("ribbon.toolbar.stamp"), "stamp", "stamp", Item{Dropdown: true, IconColor: "#e5484d"}),
			Sep(),
			B(i18n.T("ribbon.toolbar.find"), "find", "find"),
			S(
				I(i18n.T("ribbon.toolbar.fitWidth"), "fit", "zoomto:fitw"),
				I(i18n.T("ribbon.toolbar.actualSize"), "page1", "zoomto:100"),
				I(i18n.T("ribbon.toolbar.twoPages"), "cols", "pd:dual", Item{Pressed: "pd:dual"}),
			),
			Sep(),
			B(i18n.T("ribbon.toolbar.editText"), "text", "pd:et", Item{Pressed: "pd:et"}),
			B(i18n.T("ribbon.toolbar.markdownForAi"), "ai", "ai", Item{IconColor: "var(--md)"}),
			Sep(),
			S(
				I(i18n.T("ribbon.toolbar.sidebar"), "side", "flag:pdfSide", Item{Pressed: "flag:pdfSide"}),
				I(i18n.T("ribbon.toolbar.propertiesBar"), "sideR", "flag:pdfRight", Item{Pressed: "flag:pdfRight"}),
			),
		}},
		{Name: "ribbon.tab.comments", Items: []Item{
			B(i18n.T("ribbon.toolbar.highlight2"), "hl", "tool:hl", Item{Pressed: "tool:hl"}),
			B(i18n.T("ribbon.toolbar.underline"), "ul", "tool:ul", Item{Pressed: "tool:ul"}),
			B(i18n.T("ribbon.toolbar.strikethrough"), "strike", "tool:st", Item{Pressed: "tool:st"}),
			Sep(),
			B(i18n.T("ribbon.toolbar.stickyNote"), "note", "tool:note", Item{Pressed: "tool:note"}),
			B(i18n.T("ribbon.toolbar.textBox"), "textbox", "tool:text", Item{Pressed: "tool:text"}),
			B(i18n.T("ribbon.toolbar.pen"), "pen", "tool:pen", Item{Pressed: "tool:pen"}),
			S(
				I(i18n.T("ribbon.toolbar.rectangle"), "shape", "tool:rect", Item{Pressed: "tool:rect"}),
				I(i18n.T("ribbon.toolbar.oval"), "shape", "tool:ellipse", Item{Pressed: "tool:ellipse"}),
				I(i18n.T("ribbon.toolbar.arrow"), "next", "tool:arrow", Item{Pressed: "tool:arrow"}),
			),
			Sep(),
			B(i18n.T("ribbon.toolbar.commentsList"), "comment", "annlist"),
			S(
				I(i18n.T("ribbon.toolbar.showComments"), "eye", "pd:showann", Item{Pressed: "pd:showann"}),
				I(i18n.T("ribbon.toolbar.exportComments"), "share", "pd:export"),
				I(i18n.T("ribbon.toolbar.deleteAll"), "trash", "pd:delall"),
			),
		}},
		{Name: "ribbon.tab.edit", Items: []Item{
			B(i18n.T("ribbon.toolbar.editText"), "text", "pd:et", Item{Pressed: "pd:et"}),
			B(i18n.T("ribbon.toolbar.addPicture"), "image", "tool:img", Item{Pressed: "tool:img"}),
			B(i18n.T("ribbon.toolbar.addLink"), "link", "tool:link", Item{Pressed: "tool:link"}),
			Sep(),
			B(i18n.T("ribbon.toolbar.watermark"), "water", "", Item{Dropdown: true}),
			B(i18n.T("ribbon.toolbar.headerFooter"), "header", "pd:hf", Item{Dropdown: true}),
			B(i18n.T("ribbon.toolbar.pageNumber"), "pagenum", "pd:hf:num"),
			B(i18n.T("ribbon.toolbar.background"), "fill", "", Item{Dropdown: true}),
		}},
		{Name: "ribbon.tab.page", Items: []Item{
			B(i18n.T("ribbon.toolbar.insertPages"), "inspage", "pd:pg:blank", Item{Dropdown: true}),
			B(i18n.T("ribbon.toolbar.deletePages"), "delpage", "pd:pg:del"),
			B(i18n.T("ribbon.toolbar.extractPages"), "extract", "pd:pg:extract"),
			Sep(),
			B(i18n.T("ribbon.toolbar.rotate"), "rotate", "pd:pg:rotr", Item{Dropdown: true}),
			B(i18n.T("ribbon.toolbar.crop"), "crop", "pd:crop"),
			S(
				I(i18n.T("ribbon.toolbar.moveUp"), "up", "pd:pg:up"),
				I(i18n.T("ribbon.toolbar.moveDown"), "down", "pd:pg:down"),
			),
			Sep(),
			B(i18n.T("ribbon.toolbar.merge"), "merge", "tools:merge"),
			B(i18n.T("ribbon.toolbar.split"), "split", "tools:split"),
		}},
		{Name: "ribbon.tab.convert", Items: []Item{
			B(i18n.T("ribbon.toolbar.toWord"), "conv", "pd:conv:doc", Item{IconColor: "var(--doc)"}),
			B(i18n.T("ribbon.toolbar.toExcel"), "conv", "pd:conv:xls", Item{IconColor: "var(--xls)"}),
			B(i18n.T("ribbon.toolbar.toPpt"), "conv", "pd:conv:ppt", Item{IconColor: "var(--ppt)"}),
			B(i18n.T("ribbon.toolbar.toImages"), "image", "pd:conv:img", Item{Dropdown: true}),
			B(i18n.T("ribbon.toolbar.moreConversions"), "conv", "", Item{Dropdown: true}),
			Sep(),
			B(i18n.T("ribbon.toolbar.recognizeScans"), "ocr", "tools:ocr"),
			B(i18n.T("ribbon.toolbar.compress"), "zip", "tools:compress"),
			Sep(),
			B(i18n.T("ribbon.toolbar.markdownForAi"), "ai", "ai", Item{IconColor: "var(--md)"}),
		}},
		{Name: "ribbon.tab.protect", Items: []Item{
			B(i18n.T("ribbon.toolbar.encrypt"), "lock", "", Item{Dropdown: true}),
			B(i18n.T("ribbon.toolbar.redact"), "crop", "pd:redact", Item{Dropdown: true}),
			B(i18n.T("ribbon.toolbar.removeHiddenInformation"), "trash", "pd:priv"),
			Sep(),
			B(i18n.T("ribbon.toolbar.signature"), "sign", "sign", Item{IconColor: "var(--accent)"}),
			B(i18n.T("ribbon.toolbar.validateSignature"), "check", "pd:verify"),
		}},
	}
})
