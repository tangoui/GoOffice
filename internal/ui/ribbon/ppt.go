package ribbon

import "gooffice/internal/core/i18n"

var ppt = i18n.ByLocale(func() []Tab {
	return []Tab{
		{Name: "ribbon.tab.home", Items: clip(
			Sep(),
			B(i18n.T("ribbon.toolbar.newSlide"), "newslide", "p:new", Item{Dropdown: true, IconColor: "var(--ppt)"}),
			S(
				I(i18n.T("ribbon.toolbar.layout"), "layout", "", Item{Dropdown: true}),
				I(i18n.T("ribbon.toolbar.reset"), "rotate", "p:reset"),
				I(i18n.T("ribbon.toolbar.section"), "cols", "p:section"),
			),
			Sep(),
			S(
				R(
					SEL("p-font", 96, []string{"微软雅黑", "黑体", "宋体", "楷体", "Arial"}, "p:font", i18n.T("ribbon.toolbar.font")),
					SEL("p-size", 48, []string{"24", "12", "14", "16", "18", "20", "28", "32", "36", "40", "48", "60"}, "p:size", i18n.T("ribbon.toolbar.fontSize")),
					T("grow", i18n.T("ribbon.toolbar.increaseFontSize"), "p:grow"),
					T("shrink", i18n.T("ribbon.toolbar.decreaseFontSize"), "p:shrink"),
				),
				R(
					T("bold", i18n.T("ribbon.toolbar.bold"), "p:b", Item{Pressed: "p:b"}),
					T("italic", i18n.T("ribbon.toolbar.italic"), "p:i", Item{Pressed: "p:i"}),
					T("ul", i18n.T("ribbon.toolbar.underline"), "p:u", Item{Pressed: "p:u"}),
					T("strike", i18n.T("ribbon.toolbar.strikethrough"), "p:s"),
					T("fcolor", i18n.T("ribbon.toolbar.fontColor"), "p:color", Item{Dropdown: true}),
				),
			),
			Sep(),
			S(
				R(
					T("list", i18n.T("ribbon.toolbar.bullets"), "p:list"),
					T("olist", i18n.T("ribbon.toolbar.numbering"), "p:olist"),
					T("outdent", i18n.T("ribbon.toolbar.decreaseIndent"), "p:outdent"),
					T("indent", i18n.T("ribbon.toolbar.increaseIndent"), "p:indent"),
				),
				R(
					T("al", i18n.T("ribbon.toolbar.alignLeft"), "p:al:left", Item{Pressed: "p:al:left"}),
					T("alc", i18n.T("ribbon.toolbar.center"), "p:al:center", Item{Pressed: "p:al:center"}),
					T("ar", i18n.T("ribbon.toolbar.alignRight"), "p:al:right", Item{Pressed: "p:al:right"}),
					T("aj", i18n.T("ribbon.toolbar.justify"), "p:al:justify", Item{Pressed: "p:al:justify"}),
				),
			),
			Sep(),
			B(i18n.T("ribbon.toolbar.textBox"), "textbox", "p:ins:text", Item{Dropdown: true}),
			B(i18n.T("ribbon.toolbar.shapes"), "shape", "", Item{Dropdown: true}),
			B(i18n.T("ribbon.toolbar.arrange"), "layout", "", Item{Dropdown: true}),
			Sep(),
			B(i18n.T("ribbon.toolbar.fromBeginning"), "play", "p:play", Item{IconColor: "var(--ppt)"}),
			B(i18n.T("ribbon.toolbar.fromCurrentSlide"), "play", "p:playcur"),
		)},
		{Name: "ribbon.tab.insert", Items: []Item{
			B(i18n.T("ribbon.toolbar.newSlide"), "newslide", "p:new", Item{Dropdown: true, IconColor: "var(--ppt)"}),
			Sep(),
			B(i18n.T("ribbon.toolbar.table"), "table", "p:ins:table", Item{Dropdown: true}),
			B(i18n.T("ribbon.toolbar.pictures"), "image", "p:ins:img", Item{Dropdown: true}),
			B(i18n.T("ribbon.toolbar.shapes"), "shape", "", Item{Dropdown: true}),
			B(i18n.T("ribbon.toolbar.chart"), "chart", "p:ins:chart"),
			Sep(),
			B(i18n.T("ribbon.toolbar.textBox"), "textbox", "p:ins:text", Item{Dropdown: true}),
			B(i18n.T("ribbon.toolbar.wordart"), "text", "p:ins:art"),
			B(i18n.T("ribbon.toolbar.symbol"), "symbol", "", Item{Dropdown: true}),
			Sep(),
			B(i18n.T("ribbon.toolbar.headerFooter"), "header", ""),
			B(i18n.T("ribbon.toolbar.audio"), "speaker", "p:ins:audio"),
			B(i18n.T("ribbon.toolbar.video"), "play", "p:ins:video"),
		}},
		{Name: "ribbon.tab.design", Items: []Item{
			GAL([]GalleryItem{
				{Label: i18n.T("ribbon.toolbar.brandBlue"), Value: i18n.T("ribbon.toolbar.brandBlue"), Preview: "<b style='display:block;width:44px;height:26px;border-radius:3px;background:linear-gradient(135deg,#0f2a6b,#5d87ff)'></b>"},
				{Label: i18n.T("ribbon.toolbar.minimalWhite"), Value: i18n.T("ribbon.toolbar.minimalWhite"), Preview: "<b style='display:block;width:44px;height:26px;border-radius:3px;background:#fff;border:1px solid #ddd'></b>"},
				{Label: i18n.T("ribbon.toolbar.midnight"), Value: i18n.T("ribbon.toolbar.midnight"), Preview: "<b style='display:block;width:44px;height:26px;border-radius:3px;background:#0f172a'></b>"},
				{Label: i18n.T("ribbon.toolbar.warmOrange"), Value: i18n.T("ribbon.toolbar.warmOrange"), Preview: "<b style='display:block;width:44px;height:26px;border-radius:3px;background:linear-gradient(135deg,#7c2d12,#fb923c)'></b>"},
			}, "p:theme"),
			Sep(),
			B(i18n.T("ribbon.toolbar.colorScheme"), "fill", "", Item{Dropdown: true}),
			B(i18n.T("ribbon.toolbar.background"), "image", "", Item{Dropdown: true}),
			B(i18n.T("ribbon.toolbar.layout"), "layout", "", Item{Dropdown: true}),
			B(i18n.T("ribbon.toolbar.slideSize"), "paper", "", Item{Dropdown: true}),
		}},
		{Name: "ribbon.tab.transitions", Items: []Item{
			GAL([]GalleryItem{
				{Label: i18n.T("ribbon.toolbar.none"), Value: i18n.T("ribbon.toolbar.none"), Preview: "<b>—</b>"},
				{Label: i18n.T("ribbon.toolbar.fade"), Value: i18n.T("ribbon.toolbar.fade"), Preview: "<b>◐</b>"},
				{Label: i18n.T("ribbon.toolbar.push"), Value: i18n.T("ribbon.toolbar.push"), Preview: "<b>⇥</b>"},
				{Label: i18n.T("ribbon.toolbar.wipe"), Value: i18n.T("ribbon.toolbar.wipe"), Preview: "<b>▤</b>"},
				{Label: i18n.T("ribbon.toolbar.zoom2"), Value: i18n.T("ribbon.toolbar.zoom2"), Preview: "<b>⤢</b>"},
			}, "p:trans"),
			Sep(),
			B(i18n.T("ribbon.toolbar.effectOptions"), "trans", "", Item{Dropdown: true}),
			B(i18n.T("ribbon.toolbar.preview"), "play", "p:tprev"),
			S(
				I(i18n.T("ribbon.toolbar.sound"), "speaker", "p:transsound"),
				I(i18n.T("ribbon.toolbar.duration07S"), "timer", ""),
				I(i18n.T("ribbon.toolbar.applyToAll"), "check", "p:transall"),
			),
		}},
		{Name: "ribbon.tab.animations", Items: []Item{
			GAL([]GalleryItem{
				{Label: i18n.T("ribbon.toolbar.appear"), Value: i18n.T("ribbon.toolbar.appear"), Preview: "<b>✦</b>"},
				{Label: i18n.T("ribbon.toolbar.fadeIn"), Value: i18n.T("ribbon.toolbar.fadeIn"), Preview: "<b>◐</b>"},
				{Label: i18n.T("ribbon.toolbar.flyIn"), Value: i18n.T("ribbon.toolbar.flyIn"), Preview: "<b>➶</b>"},
				{Label: i18n.T("ribbon.toolbar.zoom2"), Value: i18n.T("ribbon.toolbar.zoom2"), Preview: "<b>⤢</b>"},
				{Label: i18n.T("ribbon.toolbar.floatIn"), Value: i18n.T("ribbon.toolbar.floatIn"), Preview: "<b>⇡</b>"},
				{Label: i18n.T("ribbon.toolbar.wipe"), Value: i18n.T("ribbon.toolbar.wipe"), Preview: "<b>▤</b>"},
			}, "p:anim"),
			Sep(),
			B(i18n.T("ribbon.toolbar.previewEffect"), "play", "p:aprev"),
			B(i18n.T("ribbon.toolbar.animationPane"), "anim", "p:apane", Item{Pressed: "p:apane"}),
			B(i18n.T("ribbon.toolbar.removeAnimation"), "trash", "p:adel"),
		}},
		{Name: "ribbon.tab.slideShow", Items: []Item{
			B(i18n.T("ribbon.toolbar.fromBeginning"), "play", "p:play", Item{IconColor: "var(--ppt)"}),
			B(i18n.T("ribbon.toolbar.fromCurrentSlide"), "play", "p:playcur"),
			Sep(),
			B(i18n.T("ribbon.toolbar.presenterView"), "speaker", "p:speaker"),
			B(i18n.T("ribbon.toolbar.rehearseTimings"), "timer", "p:rehearse:start"),
			Sep(),
			S(
				I(i18n.T("ribbon.toolbar.hideSlide"), "eye", "p:hide", Item{Pressed: "p:hide"}),
				I(i18n.T("ribbon.toolbar.loopSlideShow"), "rotate", "flag:ploop", Item{Pressed: "flag:ploop"}),
				I(i18n.T("ribbon.toolbar.setUpSlideShow"), "gear", "p:showset"),
				I(i18n.T("ribbon.toolbar.recordNarration"), "speaker", "p:record"),
			),
		}},
		{Name: "ribbon.tab.review", Items: []Item{
			B(i18n.T("ribbon.toolbar.spelling"), "check", ""),
			B(i18n.T("ribbon.toolbar.newComment2"), "comment", "p:comment"),
			B(i18n.T("ribbon.toolbar.compare"), "compare", "p:compare"),
		}},
		{Name: "ribbon.tab.view", Items: []Item{
			B(i18n.T("ribbon.toolbar.normal"), "layout", "p:view:normal", Item{Pressed: "p:view:normal"}),
			B(i18n.T("ribbon.toolbar.slideSorter"), "grid", "p:view:sorter", Item{Pressed: "p:view:sorter"}),
			B(i18n.T("ribbon.toolbar.readingView"), "read", "p:playcur"),
			Sep(),
			B(i18n.T("ribbon.toolbar.animationPane"), "anim", "p:apane", Item{Pressed: "p:apane"}),
			S(
				I(i18n.T("ribbon.toolbar.gridlines"), "grid", "flag:pgrid", Item{Pressed: "flag:pgrid"}),
				I(i18n.T("ribbon.toolbar.smartGuides"), "crop", "flag:pguide", Item{Pressed: "flag:pguide"}),
			),
		}},
	}
})
