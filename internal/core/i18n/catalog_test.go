package i18n

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

func TestCatalogsComplete(t *testing.T) {
	wantLocales := []string{"en", "ja", "ko", "zh-CN", "zh-TW"}
	if got := Supported(); !slices.Equal(got, wantLocales) {
		t.Fatalf("supported locales = %v, want %v", got, wantLocales)
	}
	base := readCatalog(t, "en")
	for _, tag := range wantLocales[1:] {
		catalog := readCatalog(t, tag)
		for key := range base {
			if _, ok := catalog[key]; !ok {
				t.Errorf("%s missing %s", tag, key)
			}
		}
		for key := range catalog {
			if _, ok := base[key]; !ok {
				t.Errorf("%s has unexpected key %s", tag, key)
			}
		}
	}
	walkUI(t, func(files *token.FileSet, file *ast.File) {
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || (sel.Sel.Name != "T" && sel.Sel.Name != "N") {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			key, literal := call.Args[0].(*ast.BasicLit)
			if ok && pkg.Name == "i18n" && literal && key.Kind == token.STRING {
				value, _ := strconv.Unquote(key.Value)
				if _, ok := base[value]; !ok {
					t.Errorf("%s uses missing catalog key %q", files.Position(key.Pos()), value)
				}
			}
			return true
		})
	})
}

func readCatalog(t *testing.T, tag string) map[string]json.RawMessage {
	t.Helper()
	data, err := catalogs.ReadFile("locales/" + tag + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var messages map[string]json.RawMessage
	if err := json.Unmarshal(data, &messages); err != nil {
		t.Fatal(err)
	}
	for key, msg := range messages {
		if string(msg) == `""` || string(msg) == "null" {
			t.Errorf("%s has blank message %s", tag, key)
		}
	}
	return messages
}

// These are font family identifiers, font probes, document numbering tokens,
// and language names intentionally shown in their own script.
var scriptLiteralExceptions = map[string][]string{
	"documentfont/style.go": {"字", "國", "あ", "한"},
	"layout/numbering.go":   {"〇一二三四五六七八九", "零", "十", "百", "千"},
	"shell/settings.go":     {"简体中文", "繁體中文", "日本語", "한국어"},
}
var fontFamilyFiles = []string{
	"ribbon/contextual.go", "ribbon/doc.go", "ribbon/ppt.go", "ribbon/xls.go",
	"shell/doccommands.go", "shell/pptcommands.go", "shell/pptmenus.go",
	"shell/xlscommands.go", "shell/xlsformat.go",
}

func scriptLiteralAllowed(path, value string) bool {
	file := filepath.ToSlash(path)
	prefix := filepath.ToSlash(filepath.Join("..", "..", "ui")) + "/"
	file = strings.TrimPrefix(file, prefix)
	if slices.Contains(scriptLiteralExceptions[file], value) {
		return true
	}
	return slices.Contains(fontFamilyFiles, file) &&
		slices.Contains([]string{"仿宋", "宋体", "微软雅黑", "楷体", "等线", "黑体"}, value)
}

func TestNoHardcodedUIStrings(t *testing.T) {
	walkUI(t, func(files *token.FileSet, file *ast.File) {
		ast.Inspect(file, func(node ast.Node) bool {
			literal, ok := node.(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}
			value, err := strconv.Unquote(literal.Value)
			if err != nil {
				t.Fatal(err)
			}
			if !scriptLiteralAllowed(files.Position(literal.Pos()).Filename, value) && strings.ContainsFunc(value, func(r rune) bool {
				return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
			}) {
				t.Errorf("%s contains untranslated text %q", files.Position(literal.Pos()), value)
			}
			return true
		})
	})
}

func walkUI(t *testing.T, visit func(*token.FileSet, *ast.File)) {
	t.Helper()
	files := token.NewFileSet()
	err := filepath.WalkDir(filepath.Join("..", "..", "ui"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		visit(files, file)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
