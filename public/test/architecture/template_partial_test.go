package architecture

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

var (
	nativeJet    = regexp.MustCompile(`(?s)\{\*.*?\*\}|\{\{.*?\}\}`)
	badgeBase    = regexp.MustCompile(`(?:^|[\s"'])badge(?:[\s"']|$)`)
	badgeLiteral = regexp.MustCompile(`(?:^|[\s"'])badge-([\w-]+)`)
)

// 屏蔽 Jet 表达式中的引号。动态变量的取值由 TestDynamicClassToneValuesInVocabulary 检查。
func nativePresentation(src string, report func(int, string)) (int, int, error) {
	src = nativeJet.ReplaceAllStringFunc(src, func(action string) string {
		lines := strings.Repeat("\n", strings.Count(action, "\n"))
		if strings.HasPrefix(action, "{*") {
			return lines
		}
		return "{{}}" + lines
	})
	z := html.NewTokenizer(strings.NewReader(src))
	var badges, empty int
	for line := 1; ; {
		kind := z.Next()
		start := line
		line += strings.Count(string(z.Raw()), "\n")
		if kind == html.ErrorToken {
			if z.Err() == io.EOF {
				return badges, empty, nil
			}
			return badges, empty, z.Err()
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		tag := z.Token()
		var role, classes, bound string
		for _, attr := range tag.Attr {
			switch attr.Key {
			case "class":
				classes = attr.Val
			case ":class":
				bound = attr.Val
			case "role":
				role = attr.Val
			}
		}
		if slices.Contains(strings.Fields(classes), "empty-state") {
			empty++
			if role != "status" {
				report(start, `空态必须保留 role="status"`)
			}
		}
		if tag.Data != "span" {
			continue
		}
		value := classes + " " + bound
		for _, m := range badgeLiteral.FindAllStringSubmatch(value, -1) {
			if !badgeBase.MatchString(value) {
				report(start, "徽标缺少公共 badge 基础类")
			}
			badges++
			switch m[1] {
			case "success", "warning", "danger", "mute", "info", "ok", "warn":
			default:
				report(start, "徽标档位不在公共 CSS 词表中："+m[0])
			}
		}
	}
}

func TestBadgeToneVocabulary(t *testing.T) {
	var badges, empty int
	for _, dir := range []string{"internal/templates/admin", "pkg/view/ui/templates/admin"} {
		err := filepath.WalkDir(filepath.Join(repoRoot(t), dir), func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || filepath.Ext(path) != ".html" {
				return err
			}
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			b, e, err := nativePresentation(string(body), func(line int, msg string) { t.Errorf("%s:%d %s", path, line, msg) })
			badges += b
			empty += e
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if badges == 0 || empty == 0 {
		t.Fatalf("扫描未覆盖实际模板，徽标 %d，空态 %d", badges, empty)
	}
}

func TestNativePresentationSamples(t *testing.T) {
	for _, tc := range []struct {
		src     string
		invalid bool
	}{
		{`<span class="badge badge-warn">待处理</span>`, false},
		{`<span class="badge badge-unknown"></span>`, true},
		{`<span class="badge-success"></span>`, true},
		{`<span :class='classList("badge", n > 0 ? "badge-ok" : "badge-wrong")'></span>`, true},
		{`<div role="status" class="stack empty-state"></div>`, false},
		{`<div class='empty-state'></div>`, true},
		{`{* <div class="empty-state"></div> *}`, false},
	} {
		invalid := false
		_, _, err := nativePresentation(tc.src, func(int, string) { invalid = true })
		if err != nil || invalid != tc.invalid {
			t.Errorf("%s 判定不符，违规=%v，错误=%v", tc.src, invalid, err)
		}
	}
}
