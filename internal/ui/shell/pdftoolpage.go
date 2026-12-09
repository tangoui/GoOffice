package shell

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/tangoui/tango/ui"
	"github.com/tangoui/tango/ui/a11y"
	"github.com/tangoui/tango/ui/input"
	"github.com/tangoui/tango/ui/layout"
	"github.com/tangoui/tango/ui/text"

	"gooffice/internal/core/kind"
	"gooffice/internal/core/pdf/engine"
	"gooffice/internal/core/pdf/ops"
	"gooffice/internal/ui/command"
	"gooffice/internal/ui/widget"
)

type pdfToolFile struct {
	path      string
	pages     int
	size      int64
	selection string
	password  string
	bookmarks []int
}
type pdfToolJob struct {
	mode           string
	files          []pdfToolFile
	out            string
	ranges         [][2]int
	stripBookmarks bool
	compression    ops.CompressionProfile
	language       string
	progress       func(string)
}
type pdfToolResult struct {
	before, after int64
	paths         []string
}
type pdfToolView struct {
	mode                            string
	merge                           []pdfToolFile
	split, compress, scan           []pdfToolFile
	splitMode, rangeText, countText string
	preserveBookmarks               bool
	initialized                     bool
	busy                            bool
	cancel                          context.CancelFunc
	message                         string
	dragFrom                        int
	compression                     ops.CompressionProfile
	passwordOpen, passwordRetry     bool
	password                        string
	language                        string
	passwordPaths                   []string
}

func runPDFTool(ctx context.Context, job pdfToolJob) (pdfToolResult, error) {
	if len(job.files) == 0 {
		return pdfToolResult{}, errors.New("请选择 PDF 文件")
	}
	switch job.mode {
	case "merge":
		if len(job.files) < 2 {
			return pdfToolResult{}, errors.New("请选择至少两个 PDF 文件")
		}
		dir, err := os.MkdirTemp("", "gooffice-merge-")
		if err != nil {
			return pdfToolResult{}, err
		}
		defer os.RemoveAll(dir)
		paths := make([]string, 0, len(job.files))
		for i, f := range job.files {
			path := f.path
			fileCtx := ops.WithPassword(ctx, f.password)
			if f.password != "" {
				path = filepath.Join(dir, fmt.Sprintf("%d-unlocked.pdf", i))
				if err := ops.Unlock(fileCtx, f.path, path); err != nil {
					return pdfToolResult{}, err
				}
			}
			if f.selection != "" && f.selection != "全部" {
				pages := parsePDFRange(f.selection, f.pages)
				if len(pages) == 0 {
					return pdfToolResult{}, errors.New("页面范围不对")
				}
				selected := filepath.Join(dir, fmt.Sprintf("%d.pdf", i))
				if err := ops.Extract(ctx, path, selected, pages); err != nil {
					return pdfToolResult{}, err
				}
				path = selected
			}
			paths = append(paths, path)
		}
		return pdfToolResult{paths: []string{job.out}}, ops.MergeWithBookmarks(ctx, job.out, !job.stripBookmarks, paths...)
	case "split":
		paths, err := ops.Split(ops.WithPassword(ctx, job.files[0].password), job.files[0].path, job.out, job.ranges)
		return pdfToolResult{paths: paths}, err
	case "compress":
		before, after, err := ops.CompressImages(ops.WithPassword(ctx, job.files[0].password), job.files[0].path, job.out, job.compression)
		return pdfToolResult{before: before, after: after, paths: []string{job.out}}, err
	case "ocr":
		return ocrPDFTool(ctx, job)
	default:
		return pdfToolResult{}, errors.New("未知的 PDF 工具")
	}
}

func (s *Shell) registerPDFToolPages(add func(command.Command)) {
	for _, item := range []struct {
		id, title string
		aliases   []string
	}{
		{"merge", "合并 PDF", []string{"tools:merge", "merge"}}, {"split", "拆分 PDF", []string{"tools:split", "split"}},
		{"compress", "压缩 PDF", []string{"tools:compress", "zip"}},
		{"ocr", "扫描件识别", []string{"tools:ocr", "ocr"}},
	} {
		for _, id := range item.aliases {
			add(command.Command{ID: id, Label: item.title, Run: func(string) { s.openPDFTools(item.id) }})
		}
	}
}

func (s *Shell) openPDFTools(mode string) {
	t := &s.pdf.tools
	if !t.initialized {
		t.initialized, t.preserveBookmarks = true, true
		t.splitMode = "每页一个文件"
		t.compression = ops.Balanced
		t.language = "chi_sim+eng"
		t.countText = "1"
	}
	if !t.busy {
		t.mode = mode
	}
	s.ws.OpenPanel(kind.Tools)
}

func (s *Shell) addPDFToolFiles(paths []string) {
	t := &s.pdf.tools
	t.passwordPaths = append(t.passwordPaths[:0], paths...)
	t.passwordOpen, t.passwordRetry, t.password = false, false, ""
	s.loadPDFToolFiles()
}

func (s *Shell) loadPDFToolFiles() {
	t := &s.pdf.tools
	for len(t.passwordPaths) != 0 {
		path := t.passwordPaths[0]
		if k, _ := kind.FromPath(path); k != kind.PDF {
			widget.Toast("请选择 PDF 文件")
			t.passwordPaths = t.passwordPaths[1:]
			continue
		}
		eng, err := sharedPDFEngine()
		if err != nil {
			widget.Toast(err.Error())
			return
		}
		doc, err := eng.Open(context.Background(), path, t.password)
		if errors.Is(err, engine.ErrPassword) {
			t.passwordOpen, t.passwordRetry = true, t.passwordOpen
			return
		}
		t.passwordPaths = t.passwordPaths[1:]
		password := t.password
		t.passwordOpen, t.passwordRetry, t.password = false, false, ""
		if err != nil {
			widget.Toast(err.Error())
			continue
		}
		f := pdfToolFile{path: path, pages: doc.PageCount(), selection: "全部", password: password}
		for _, entry := range doc.Outline() {
			if entry.Page >= 0 {
				f.bookmarks = append(f.bookmarks, entry.Page+1)
			}
		}
		_ = doc.Close()
		if st, err := os.Stat(path); err == nil {
			f.size = st.Size()
		}
		switch t.mode {
		case "merge":
			t.merge = append(t.merge, f)
		case "split":
			t.split = []pdfToolFile{f}
		case "compress":
			t.compress = []pdfToolFile{f}
		case "ocr":
			t.scan = []pdfToolFile{f}
		}
		if t.mode != "merge" {
			t.passwordPaths = nil
			return
		}
	}
}

func (s *Shell) pickPDFToolFiles() {
	if s.opener == nil {
		return
	}
	paths, err := s.opener(kind.PDF)
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	s.addPDFToolFiles(paths)
}

func (s *Shell) currentPDFToolFiles() []pdfToolFile {
	t := &s.pdf.tools
	switch t.mode {
	case "split":
		return t.split
	case "compress":
		return t.compress
	case "ocr":
		return t.scan
	default:
		return t.merge
	}
}

func pdfSplitRanges(file pdfToolFile, mode, rangeText, countText string) [][2]int {
	var ranges [][2]int
	switch mode {
	case "按页码范围":
		for _, part := range strings.FieldsFunc(rangeText, func(r rune) bool { return r == ',' || r == '，' }) {
			p := parsePDFRange(strings.ReplaceAll(strings.TrimSpace(part), " ", ""), file.pages)
			if len(p) > 0 {
				ranges = append(ranges, [2]int{p[0], p[len(p)-1]})
			}
		}
	case "按书签拆分":
		starts := append([]int{1}, file.bookmarks...)
		slices.Sort(starts)
		starts = slices.Compact(starts)
		for i, start := range starts {
			end := file.pages
			if i+1 < len(starts) {
				end = starts[i+1] - 1
			}
			ranges = append(ranges, [2]int{start, end})
		}
	default:
		n, err := strconv.Atoi(countText)
		if err != nil || n < 1 {
			return nil
		}
		n = min(n, file.pages)
		for page := 1; page <= file.pages; page += n {
			ranges = append(ranges, [2]int{page, min(file.pages, page+n-1)})
		}
	}
	return ranges
}

func formatPDFBytes(size int64) string {
	if size >= 1<<20 {
		return fmt.Sprintf("%.1f MB", float64(size)/(1<<20))
	}
	return fmt.Sprintf("%.1f KB", float64(size)/1024)
}

func (s *Shell) drawPDFTools(c *ui.Context) {
	t := &s.pdf.tools
	p := s.palette()
	ui.Scroll(c, func() {
		ui.Column(c, func() {
			ui.Row(c, func() {
				s.drawBadge(c, kind.PDF, 38, 36, 13)
				ui.Column(c, func() {
					label(c, "PDF 工具", 19, p.Ink).Weight(text.Weight(700))
					label(c, "全部在本机处理，文件不会上传到任何服务器", 13, p.Ink3)
				}, layout.Gap(2))
			}, layout.Gap(12), layout.Middle())
			ui.Row(c, func() {
				for _, entry := range [][2]string{{"merge", "合并"}, {"split", "拆分"}, {"compress", "压缩"}, {"ocr", "扫描件识别"}} {
					box := ui.Row(c, func() { label(c, entry[1], 13, p.Ink2) }, layout.H(30), layout.PadVH(0, 12), layout.Middle()).Radius(7)
					if t.mode == entry[0] {
						box.Bg(p.Panel).Border(1, p.Line).A11yState(a11y.Selected)
					}
					hit := buttonHit(c, box, entry[1], t.busy, p.Hover)
					if hit.Clicked && !t.busy {
						t.mode = entry[0]
						t.message = ""
						c.Invalidate()
					}
				}
			}, layout.Gap(4))
			s.drawPDFToolCard(c)
		}, layout.W(min(900, c.Size().W-56)), layout.Gap(16))
	}, layout.Grow(1), layout.MinH(0), layout.PadVH(24, 28), layout.AlignItems(layout.AlignCenter)).Bg(p.App)
	s.drawPDFToolPassword(c)
}

func (s *Shell) drawPDFToolPassword(c *ui.Context) {
	t := &s.pdf.tools
	if len(t.passwordPaths) == 0 || !t.passwordOpen {
		return
	}
	widget.Dialog(c, &widget.DialogSpec{Title: "输入密码", Width: 420, Centered: true, OK: "打开",
		Body: func(c *ui.Context, _ int) {
			ui.Column(c, func() {
				label(c, filepath.Base(t.passwordPaths[0]), 13, s.palette().Ink2)
				s.pdfFormRow(c, "打开密码", func() { ui.Input(c, &t.password).Password().A11yLabel("打开密码").Layout(layout.Grow(1)) })
				if t.passwordRetry {
					label(c, "密码不正确，请重试", 12, s.palette().Err)
				}
			}, layout.Pad(16), layout.Gap(8))
		}, OnOK: func() bool {
			s.loadPDFToolFiles()
			return !t.passwordOpen
		}}, &t.passwordOpen)
	if !t.passwordOpen {
		t.password = ""
		t.passwordPaths = nil
	}
}

func (s *Shell) drawPDFToolCard(c *ui.Context) {
	t := &s.pdf.tools
	p := s.palette()
	files := s.currentPDFToolFiles()
	ui.Column(c, func() {
		var action func()
		for i, f := range files {
			if run := s.drawPDFToolFile(c, i, f); run != nil {
				action = run
			}
		}
		if action != nil {
			action()
			c.Invalidate()
		}
		if t.mode == "merge" || len(files) == 0 {
			ui.Row(c, func() {
				if ui.Button(c, "＋ 添加文件").Disabled(t.busy).Clicked() {
					s.pickPDFToolFiles()
					c.Invalidate()
				}
			}, layout.PadVH(10, 14))
		}
		if t.mode == "split" && len(files) > 0 {
			ui.Column(c, func() {
				ui.Select(c, &t.splitMode, ui.Opts("每页一个文件", "按页码范围", "按书签拆分")).A11yLabel("拆分方式").Disabled(t.busy)
				if t.splitMode == "按页码范围" {
					ui.Input(c, &t.rangeText).A11yLabel("页码范围").Placeholder("例如 1-3, 4-8, 9-12").Disabled(t.busy)
				} else if t.splitMode != "按书签拆分" {
					ui.Row(c, func() {
						label(c, "每", 13, p.Ink2)
						ui.Input(c, &t.countText).A11yLabel("每份页数").Width(64).Disabled(t.busy)
						label(c, "页拆成一个文件", 13, p.Ink2)
					}, layout.Gap(6), layout.Middle())
				}
			}, layout.PadVH(6, 14), layout.Gap(8))
		}
		if t.mode == "compress" && len(files) > 0 {
			s.drawPDFCompressionProfiles(c, t)
			label(c, "文字和矢量图形不压缩，只降低图片分辨率", 13, p.Ink2).Layout(layout.PadVH(8, 14))
		}
		if t.mode == "ocr" && len(files) > 0 {
			s.drawPDFOCRLanguages(c, t)
			label(c, "识别后可以搜索、选中和复制文字。首次使用会下载语言包。", 13, p.Ink2).Layout(layout.PadVH(8, 14))
		}
		ui.Div(c, layout.H(1)).Bg(p.Line)
		ui.Row(c, func() {
			status := t.message
			if t.mode == "merge" && status == "" {
				count := 0
				for _, f := range files {
					if f.selection == "" || f.selection == "全部" {
						count += f.pages
					} else {
						count += len(parsePDFRange(f.selection, f.pages))
					}
				}
				status = fmt.Sprintf("共 %d 个文件 · 合并后 %d 页", len(files), count)
			}
			label(c, status, 13, p.Ink2).Ellipsis().Layout(layout.Grow(1), layout.MinW(0))
			if t.busy {
				if ui.Button(c, "取消").Clicked() {
					t.cancel()
					t.message = "正在取消…"
					c.Invalidate()
				}
				return
			}
			if t.mode == "merge" {
				ui.Checkbox(c, "保留书签", &t.preserveBookmarks)
			}
			title, required := "合并为一个 PDF", 2
			if t.mode == "split" {
				title, required = "开始拆分", 1
			} else if t.mode == "compress" {
				title, required = "压缩", 1
			} else if t.mode == "ocr" {
				title, required = "开始识别", 1
			}
			ui.ConfigProvider(c).PrimaryColor(p.PDF).Body(func() {
				if ui.Button(c, title).Primary().Disabled(len(files) < required).Clicked() {
					s.startPDFTool()
					c.Invalidate()
				}
			})
		}, layout.PadVH(12, 14), layout.Middle(), layout.Gap(12))
	}, layout.Gap(2)).Bg(p.Panel).Border(1, p.Line).Radius(10)
}

func (s *Shell) drawPDFToolFile(c *ui.Context, index int, f pdfToolFile) (action func()) {
	p := s.palette()
	t := &s.pdf.tools
	row := ui.Row(c, func() {
		if t.mode == "merge" {
			label(c, "⋮⋮", 16, p.Ink3)
		}
		s.drawBadge(c, kind.PDF, 26, 20, 9)
		ui.Column(c, func() {
			label(c, filepath.Base(f.path), 13, p.Ink).Ellipsis()
			label(c, fmt.Sprintf("%d 页 · %s", f.pages, formatPDFBytes(f.size)), 11, p.Ink3)
		}, layout.Grow(1), layout.MinW(0), layout.Gap(3))
		if t.mode == "merge" {
			ui.Input(c, &t.merge[index].selection).A11yLabel("页码范围").Width(135).Disabled(t.busy)
			for i, item := range [][2]string{{"上移", "up"}, {"下移", "down"}, {"移除", "x"}} {
				box := ui.Row(c, func() { s.symbol(c, item[1], 14, p.Ink2) }, layout.Size(24, 24), layout.Center(), layout.Middle()).Radius(5)
				if buttonHit(c, box, item[0], t.busy || i == 0 && index == 0 || i == 1 && index == len(t.merge)-1, p.Hover).Clicked {
					action = func() {
						if i == 2 {
							t.merge = slices.Delete(t.merge, index, index+1)
						} else {
							s.movePDFToolFile(index, index+2*i-1)
						}
					}
				}
			}
		} else if ui.Button(c, "换一个文件").Disabled(t.busy).Clicked() {
			s.pickPDFToolFiles()
			c.Invalidate()
		}
	}, layout.H(62), layout.PadVH(10, 14), layout.Middle(), layout.Gap(10))
	ui.Div(c, layout.H(1)).Bg(p.Hair)
	if t.mode != "merge" || t.busy {
		return
	}
	for _, e := range c.PointerEvents() {
		if !row.Rect().Contains(e.Pos) || e.Button != input.ButtonLeft {
			continue
		}
		if e.Kind == input.Press && e.Pos.X < row.Rect().X+40 {
			t.dragFrom = index + 1
		}
		if e.Kind == input.Release && t.dragFrom != 0 {
			from := t.dragFrom - 1
			t.dragFrom = 0
			action = func() { s.movePDFToolFile(from, index) }
		}
	}

	return action
}
func (s *Shell) movePDFToolFile(from, to int) {
	t := &s.pdf.tools
	if from < 0 || to < 0 || from >= len(t.merge) || to >= len(t.merge) || from == to {
		return
	}
	f := t.merge[from]
	t.merge = slices.Delete(t.merge, from, from+1)
	t.merge = slices.Insert(t.merge, to, f)
}

func (s *Shell) startPDFTool() {
	t := &s.pdf.tools
	files := s.currentPDFToolFiles()
	if s.pdf.output == nil || len(files) == 0 || t.busy {
		return
	}
	job := pdfToolJob{mode: t.mode, files: slices.Clone(files), stripBookmarks: !t.preserveBookmarks, compression: t.compression, language: t.language}
	base := strings.TrimSuffix(filepath.Base(files[0].path), filepath.Ext(files[0].path))
	name := base + "（合并）.pdf"
	if t.mode == "split" {
		job.ranges = pdfSplitRanges(files[0], t.splitMode, t.rangeText, t.countText)
		if len(job.ranges) == 0 {
			widget.Toast("页面范围不对")
			return
		}
		name = "拆分结果"
	} else if t.mode == "compress" {
		name = base + "（压缩）.pdf"
	} else if t.mode == "ocr" {
		name = base + "（OCR）.pdf"
	}
	out, err := s.pdf.output("选择输出位置", name, t.mode == "split")
	if err != nil {
		s.pdfDialogError(err)
		return
	}
	if t.mode != "split" {
		if filepath.Ext(out) == "" {
			out += ".pdf"
		}
		for _, f := range files {
			if samePDFPath(f.path, out) {
				widget.Toast("请选择其他保存位置")
				return
			}
		}
	}
	job.out = out
	ctx, cancel := context.WithCancel(context.Background())
	t.cancel = cancel
	t.busy = true
	t.message = "正在处理…"
	post := s.pdf.post
	job.progress = func(message string) {
		if post != nil {
			post(func() { t.message = message })
		} else {
			t.message = message
		}
	}
	work := func() {
		result, err := runPDFTool(ctx, job)
		complete := func() {
			t.busy = false
			t.cancel = nil
			switch {
			case errors.Is(err, context.Canceled):
				t.message = "已取消"
			case err != nil:
				t.message = err.Error()
			case job.mode == "compress":
				t.message = fmt.Sprintf("压缩完成 · %s → %s", formatPDFBytes(result.before), formatPDFBytes(result.after))
			case job.mode == "ocr":
				t.message = "识别完成，已保存为“" + filepath.Base(job.out) + "”"
			case job.mode == "split":
				t.message = fmt.Sprintf("已拆分为 %d 个文件", len(result.paths))
			default:
				t.message = "已合并为“" + filepath.Base(job.out) + "”"
			}
		}
		defer cancel()
		if post == nil {
			complete()
		} else {
			post(complete)
		}
	}
	if post == nil {
		work()
	} else {
		go work()
	}
}

func (s *Shell) cancelPDFTool() {
	if cancel := s.pdf.tools.cancel; cancel != nil {
		cancel()
	}
}

func (s *Shell) drawPDFCompressionProfiles(c *ui.Context, t *pdfToolView) {
	p := s.palette()
	ui.Row(c, func() {
		for i, profile := range [][2]string{
			{"高画质", "适合打印，几乎看不出差别"},
			{"均衡（推荐）", "屏幕阅读清晰，适合发邮件"},
			{"最小体积", "文字仍清楚，图片会变模糊"},
		} {
			selected := t.compression == ops.CompressionProfile(i)
			card := ui.Column(c, func() {
				label(c, profile[0], 13, p.Ink).Strong()
				ui.Text(c, profile[1]).Size(12).Color(p.Ink3)
			}, layout.Grow(1), layout.Basis(0), layout.Pad(12), layout.Gap(4)).Bg(p.Panel).Border(1, p.Line).Radius(7)
			if selected {
				card.Border(1, p.PDF).A11yState(a11y.Selected)
			}
			if buttonHit(c, card, profile[0], t.busy, p.Hover).Clicked {
				t.compression = ops.CompressionProfile(i)
				c.Invalidate()
			}
		}
	}, layout.PadVH(12, 14), layout.Gap(8))
}
