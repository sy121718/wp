package templates

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// 扫描交付用复合文件系统，新增页面与嵌套目录不再需要手工登记。
// 基座另有双端检查，画布内的独立站点文档不消费控制台令牌。
var pageStyleFiles = func() []string {
	assets, err := StaticAssets()
	if err != nil {
		panic(err)
	}
	var files []string
	for _, key := range assets.Keys() {
		if !strings.HasPrefix(key, "css/") || !strings.HasSuffix(key, ".css") || strings.HasSuffix(key, ".min.css") {
			continue
		}
		name := strings.TrimPrefix(key, "css/")
		switch name {
		case "ui.css", "theme.css", "editor.css", "editor-a11y.css", "media-lib.css", "canvas-chrome.css":
			continue
		}
		files = append(files, name)
	}
	return files
}()

var backendStaticCSSFiles = func() []string {
	files := []string{
		"static/css/theme.css",
		"static/css/editor.css",
		"static/css/media-lib.css",
		"static/css/editor-a11y.css",
	}
	for _, name := range pageStyleFiles {
		files = append(files, "static/css/"+name)
	}
	return files
}()

var reSkyTokenDef = regexp.MustCompile(`(?m)^\s*[ \t]*(--sky-c-[a-z0-9-]+)\s*:`)

func readBackendStaticCSS(t *testing.T, rel string) string {
	t.Helper()
	b, err := AssetFile(strings.TrimPrefix(rel, "static/"))
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", rel, err)
	}
	return string(b)
}

func backendStaticSkyRefs(t *testing.T) map[string]map[string]bool {
	t.Helper()
	out := map[string]map[string]bool{}
	for _, rel := range backendStaticCSSFiles {
		src := stripThemeAliasBlock(uiCssStripComments(readBackendStaticCSS(t, rel)))
		refs := map[string]bool{}
		for _, m := range reAnyTokenRef.FindAllStringSubmatch(src, -1) {
			if strings.HasPrefix(m[1], "--sky-c-") {
				refs[m[1]] = true
			}
		}
		out[rel] = refs
	}
	return out
}

func backendStaticOwnedTokens(t *testing.T) map[string]bool {
	t.Helper()
	owned := map[string]bool{}
	for _, rel := range backendStaticCSSFiles {
		src := stripThemeAliasBlock(uiCssStripComments(readBackendStaticCSS(t, rel)))
		for _, m := range reSkyTokenDef.FindAllStringSubmatch(src, -1) {
			owned[m[1]] = true
		}
	}
	return owned
}

func stripThemeAliasBlock(src string) string {
	if block := reDataThemeBlock.FindString(src); block != "" {
		return strings.Replace(src, block, "", 1)
	}
	return src
}

var backendTokensWithoutSupplier = map[string]string{}

func backendStaticAliasConsumers(t *testing.T) map[string]bool {
	t.Helper()
	owned := backendStaticOwnedTokens(t)
	out := map[string]bool{}
	for _, refs := range backendStaticSkyRefs(t) {
		for name := range refs {
			if owned[name] {
				continue
			}
			if _, registered := backendTokensWithoutSupplier[name]; registered {
				continue
			}
			out[name] = true
		}
	}
	return out
}

func TestBackendStaticCSSUsesSingleNamespace(t *testing.T) {
	total := 0
	for _, rel := range backendStaticCSSFiles {
		src := stripThemeAliasBlock(uiCssStripComments(readBackendStaticCSS(t, rel)))
		if hits := reBackendTokenRef.FindAllString(src, -1); len(hits) > 0 {
			t.Errorf("%s 仍有 %d 处后台令牌直接引用 %v：后台静态样式与基座共用同一个命名空间，"+
				"取值由 theme.css 的 [data-theme] 别名段统一转供（UIK-003 第四层）",
				rel, len(hits), hits[:min(3, len(hits))])
		}
		for _, m := range reAnyTokenRef.FindAllStringSubmatch(src, -1) {
			if strings.HasPrefix(m[1], "--sky-c-") {
				total++
			}
		}
	}

	if total < 80 {
		t.Errorf("后台静态样式只解析出 %d 处 --sky-c-* 引用（预期 ≥80）：解析口径可能已失效", total)
	}
}

func TestBackendStaticCSSTokensHaveSupplier(t *testing.T) {
	aliases := backendAliases(t)
	owned := backendStaticOwnedTokens(t)
	refs := backendStaticSkyRefs(t)

	referenced := map[string]bool{}
	var unsourced []string
	for rel, set := range refs {
		for name := range set {
			referenced[name] = true
			if _, ok := aliases[name]; ok {
				continue
			}
			if owned[name] {
				continue
			}
			if _, ok := backendTokensWithoutSupplier[name]; ok {
				continue
			}
			unsourced = append(unsourced, rel+" → "+name)
		}
	}
	sort.Strings(unsourced)
	if len(unsourced) > 0 {
		t.Errorf("这些引用没有来源 %v：槽必须有供给者（别名段 / 本文件自有定义 / backendTokensWithoutSupplier 登记），"+
			"否则一旦别名段漏条就会静默退化成写死的亮色值", unsourced)
	}

	for name := range backendTokensWithoutSupplier {
		if !referenced[name] {
			t.Errorf("backendTokensWithoutSupplier 登记的 %s 已无人引用：请从登记表里删掉", name)
		}
		if _, ok := aliases[name]; ok {
			t.Errorf("%s 已在别名段供给，登记表里的「无供给」说明已过期", name)
		}
		if owned[name] {
			t.Errorf("%s 已由后台静态样式自定义，登记表里的「无供给」说明已过期", name)
		}
	}

	if len(referenced) < 10 {
		t.Fatalf("后台静态样式只引用到 %d 个槽（预期 ≥10）：解析口径可能已失效", len(referenced))
	}
}

func TestBackendStaticCSSOwnedTokensAreReferenced(t *testing.T) {
	owned := backendStaticOwnedTokens(t)
	refs := backendStaticSkyRefs(t)
	referenced := map[string]bool{}
	for _, set := range refs {
		for name := range set {
			referenced[name] = true
		}
	}
	var dead []string
	for name := range owned {
		if !referenced[name] {
			dead = append(dead, name)
		}
	}
	sort.Strings(dead)
	if len(dead) > 0 {
		t.Errorf("这些槽在后台静态样式里定义却无人引用 %v：死定义应当删除", dead)
	}
}

func TestUICSSCarriesNoLegacyPagesSelectors(t *testing.T) {
	sels := uiCssSelectors(readBackendStaticCSS(t, "static/css/ui.css"))
	if len(sels) < 50 {
		t.Fatalf("ui.css 只解析出 %d 个选择器（预期 ≥50）：解析口径可能已失效", len(sels))
	}
	for _, sel := range sels {
		if strings.Contains(sel, ".pages-") {
			t.Errorf("ui.css 仍有旧桥接选择器 %q：pages-* 已按归位判据迁到基座公共类，"+
				"基座里不该再出现这个前缀（防回流，UIK-003 第四层）", sel)
		}
	}
}

func TestBackendThemeLayerOrder(t *testing.T) {
	src := strings.TrimSpace(uiCssStripComments(readBackendStaticCSS(t, "static/css/theme.css")))
	layers := []string{"tokens", "reset", "base", "components", "layout", "pages", "utilities"}
	order := "@layer " + strings.Join(layers, ", ") + ";"
	if !strings.HasPrefix(src, order) {
		t.Fatalf("theme.css 首条声明应为 %s", order)
	}
	src = strings.TrimSpace(src[len(order):])
	used := map[string]bool{}
	for src != "" {
		open := strings.IndexByte(src, '{')
		if open < 0 || !strings.HasPrefix(src, "@layer ") {
			t.Fatalf("主题存在未分层的规则 %q", src[:min(80, len(src))])
		}
		name := strings.TrimSpace(src[len("@layer "):open])
		close := matchBrace(src, open)
		if close <= open || src[close] != '}' || !strings.Contains(src[open+1:close], "{") {
			t.Fatalf("主题层 %s 为空或未闭合", name)
		}
		used[name] = true
		src = strings.TrimSpace(src[close+1:])
	}
	for _, layer := range layers {
		if !used[layer] {
			t.Errorf("主题未落实 %s 层", layer)
		}
		delete(used, layer)
	}
	if len(used) > 0 {
		t.Errorf("主题有未声明层 %v", used)
	}
}

func TestBackendScaleAndStackTokens(t *testing.T) {
	const family = `--(?:space|text|radius|ui-sp|ui-r|ui-fs|ui-skin-r|sky-space|sky-radius|sky-fs|z)-[a-z0-9-]+`
	defs := regexp.MustCompile(`(` + family + `)\s*:\s*([^;}]+)`)
	ref := regexp.MustCompile(`^` + family + `$`)
	scaleValues := map[string]string{}
	retired := regexp.MustCompile(`--(?:(?:sp|r|fs)-[a-z0-9-]+|ui-sp-\d+)\b|\.page-head--sticky\b|z-index\s*:\s*\d{2,}\b`)
	tokens := map[string]string{}
	refs := map[string]string{}
	for _, rel := range append([]string{"static/css/ui.css"}, backendStaticCSSFiles...) {
		src := uiCssStripComments(readBackendStaticCSS(t, rel))
		if bad := retired.FindString(src); bad != "" {
			t.Errorf("%s 存在退役的尺度、层级或页头规则 %s", rel, bad)
		}
		for _, m := range defs.FindAllStringSubmatch(src, -1) {
			name, value := m[1], strings.TrimSpace(m[2])
			if _, exists := tokens[name]; exists {
				t.Errorf("%s 重复定义 %s", rel, name)
			}
			tokens[name] = value
			if strings.HasPrefix(name, "--space-") || strings.HasPrefix(name, "--radius-") || strings.HasPrefix(name, "--text-") {
				prefix, _, _ := strings.Cut(name[2:], "-")
				key := prefix + ":" + value
				if other, found := scaleValues[key]; found {
					t.Errorf("尺度 %s 与 %s 重复取值 %s", name, other, value)
				}
				scaleValues[key] = name
			}
			if (strings.HasPrefix(name, "--ui-") || strings.HasPrefix(name, "--sky-")) && !strings.HasPrefix(value, "var(") {
				t.Errorf("%s 的 %s 应转供主题尺度，实际 %s", rel, name, value)
			}
		}
		for _, m := range reAnyTokenRef.FindAllStringSubmatch(src, -1) {
			if ref.MatchString(m[1]) {
				refs[m[1]] = rel
			}
		}
	}
	for name, rel := range refs {
		if _, ok := tokens[name]; !ok {
			t.Errorf("%s 引用无供给令牌 %s", rel, name)
		}
	}
	prev := 0
	for _, name := range []string{"--z-sticky", "--z-panel", "--z-dropdown", "--z-popover", "--z-drawer", "--z-toast"} {
		n, err := strconv.Atoi(tokens[name])
		if err != nil || n <= prev {
			t.Errorf("语义层级 %s=%q 应为递增整数", name, tokens[name])
		}
		prev = n
		delete(tokens, name)
	}
	for name := range tokens {
		if strings.HasPrefix(name, "--z-") {
			t.Errorf("额外层级 %s", name)
		}
	}
}
