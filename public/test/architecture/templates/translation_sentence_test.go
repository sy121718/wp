package templates

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// 检查连续取词夹值、词条紧贴数据字段、固定格式拼接。独立标签和完整译文的参数保留。
const literalText = `\{\{\s*t\s*\(\s*"\w+"\s*,\s*"(?:[^"\\]|\\.)*"\s*\)\s*\}\}`
const adjacentField = `\{\{\s*(?:\w*\.)+\w+\s*\}\}`

var sentenceComment = regexp.MustCompile(`(?s)\{\*.*?\*\}|<!--.*?-->`)
var sentenceBranch = regexp.MustCompile(`\{\{\s*(?:else|end)\s*\}\}`)
var splitTranslation = regexp.MustCompile(
	literalText + `\s*(?:\{\{\s*[\w.]+(?:\([^{}]*\))?\s*\}\}\s*)?\{\{\s*t\s*\(` +
		`|` + literalText + adjacentField + `|` + adjacentField + literalText +
		`|(?:\{\{[^{}]*|:[\w-]+\s*=\s*['"])\bsprintf\s*\(\s*"[^"]*%[^"]*"\s*,\s*t\s*\(`)

func splitSentenceLines(source string) []int {
	source = sentenceComment.ReplaceAllStringFunc(source, func(comment string) string { return strings.Repeat("\n", strings.Count(comment, "\n")) })
	var lines []int
	for _, span := range splitTranslation.FindAllStringIndex(source, -1) {
		part := source[span[0]:span[1]]
		if sentenceBranch.MatchString(part) {
			continue
		}
		lines = append(lines, 1+strings.Count(source[:span[0]], "\n"))
	}
	return lines
}

func TestTranslationSentenceSamples(t *testing.T) {
	for source, want := range map[string]int{
		`{{t("themeHead","主题设置：")}}{{.ThemeName}}`:                    1,
		`{{stale.Total}}{{ t("tail"," 页") }}`:                         1,
		`<p>sprintf("%s%s", t("example","示例"), name)</p>`:             0,
		`{{if a}}{{t("yes","是")}}{{end}}{{t("label","标签")}}`:          0,
		`{{ t("prefix","删除") }}{{ row.Title }}{{ t("suffix", "？") }}`: 1,
		`{{t("pause","暂停")}}{{t(reason, other)}}`:                     1,
		`<button :title='sprintf("%s%s", t("edit","编辑"), title)'>`:    1,
		`{{if a}}{{t("yes","是")}}{{else}}{{t("no","否")}}{{end}}`:      0,
		`{{t("confirm","删除 {title}？",map("title",row.Title))}}`:       0,
		`{* {{t("a","前")}}{{n}}{{t("b","后")}} *}`:                     0,
	} {
		if got := splitSentenceLines(source); len(got) != want {
			t.Errorf("%s 命中 %v，期望 %d 处", source, got, want)
		}
	}
}

func TestTemplatesUseCompleteTranslations(t *testing.T) {
	for _, root := range []string{"../../internal", "../../pkg", "../../cmd"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && d.Name() == "testdata" {
				return filepath.SkipDir
			}
			if d.IsDir() || filepath.Ext(path) != ".html" {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, line := range splitSentenceLines(string(src)) {
				t.Errorf("%s:%d 请使用完整译文和具名参数，避免拼句", path, line)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
