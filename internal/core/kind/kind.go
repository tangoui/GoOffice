package kind

import (
	"path/filepath"
	"strings"
)

type Kind uint8

const (
	Home Kind = iota
	PDF
	XLS
	DOC
	PPT
	AI
	Tools
)

func FromPath(path string) (Kind, bool) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".pdf", ".ofd":
		return PDF, true
	case ".xlsx", ".xlsm", ".csv", ".xls", ".et", ".ods":
		return XLS, true
	case ".docx", ".doc", ".wps", ".odt", ".rtf", ".txt", ".html", ".htm":
		return DOC, true
	case ".pptx", ".ppt", ".dps", ".odp":
		return PPT, true
	default:
		return Home, false
	}
}

func (k Kind) Label() string {
	switch k {
	case Home:
		return "首页"
	case PDF:
		return "PDF"
	case XLS:
		return "表格"
	case DOC:
		return "文字"
	case PPT:
		return "演示"
	case AI:
		return "转给 AI"
	case Tools:
		return "PDF 工具"
	}
	return ""
}

func (k Kind) Badge() string {
	switch k {
	case PDF:
		return "PDF"
	case XLS:
		return "XLS"
	case DOC:
		return "DOC"
	case PPT:
		return "PPT"
	}
	return ""
}
