package feature

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"go_wp/pkg/view/jet"
	"go_wp/public/lang"
)

const (
	mailI18nGuardProjectRoot = "../../../.."

	mailI18nGuardTemplateDir = "internal/templates/admin/mail"
	mailI18nGuardModuleDir   = "internal/module/mail"

	mailI18nGuardSeedDir = "public/schema/tables"

	mailI18nGuardMinUsedKeys = 50
)

var (
	mailI18nGuardUsedRe = regexp.MustCompile(`"((?:ml|ErrMl|MsgMl)[A-Z][A-Za-z0-9]*)"`)

	mailI18nGuardSeedRe = regexp.MustCompile(`'((?:ml|ErrMl|MsgMl)[A-Z][A-Za-z0-9]*)'`)

	// 出厂词库里的邮件 key 形态（与取词侧同一前缀口径）。
	mailI18nGuardSeededKeyShape = regexp.MustCompile(`^(?:ml|ErrMl|MsgMl)[A-Z][A-Za-z0-9]*$`)
)

func mailI18nGuardTrim(hit string) string {
	return strings.Trim(strings.TrimSpace(hit), `"'`)
}

func mailI18nGuardUsedKeys(src string) []string {
	seen := map[string]bool{}
	var out []string
	for _, hit := range mailI18nGuardUsedRe.FindAllString(src, -1) {
		key := mailI18nGuardTrim(hit)
		if key != "" && !seen[key] {
			seen[key] = true
			out = append(out, key)
		}
	}
	return out
}

func mailI18nGuardSeededKeys(src string) []string {
	seen := map[string]bool{}
	var out []string
	for _, hit := range mailI18nGuardSeedRe.FindAllString(src, -1) {
		key := mailI18nGuardTrim(hit)
		if key != "" && !seen[key] {
			seen[key] = true
			out = append(out, key)
		}
	}
	return out
}

// 两项门禁都按生产规则展开正文、属性和组件取词。指令有误时直接报错。
func mailI18nGuardSource(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if filepath.Ext(path) == ".html" {
		return jet.ExpandAdminSugar(filepath.ToSlash(path), string(raw))
	}
	return string(raw), nil
}

func mailI18nGuardCollect(t *testing.T, dir string, wantExt map[string]bool, extract func(string) []string) []string {
	t.Helper()

	abs := filepath.Join(mailI18nGuardProjectRoot, dir)
	if _, err := os.Stat(abs); err != nil {
		t.Fatalf("扫描目录 %s 不存在（守卫会静默空转）: %v", dir, err)
	}

	seen := map[string]bool{}
	var out []string
	files := 0
	err := filepath.WalkDir(abs, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !wantExt[filepath.Ext(path)] {
			return nil
		}
		src, err := mailI18nGuardSource(path)
		if err != nil {
			return err
		}
		files++
		for _, key := range extract(src) {
			if !seen[key] {
				seen[key] = true
				out = append(out, key)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("遍历 %s 失败: %v", dir, err)
	}
	if files == 0 {
		t.Fatalf("%s 下没有可扫描的文件（后缀过滤写错会让守卫空转）", dir)
	}
	sort.Strings(out)
	return out
}

func TestMailI18nUsedKeysAreSeeded(t *testing.T) {
	used := mailI18nGuardCollect(t, mailI18nGuardTemplateDir, map[string]bool{".html": true}, mailI18nGuardUsedKeys)
	used = append(used, mailI18nGuardCollect(t, mailI18nGuardModuleDir, map[string]bool{".go": true}, mailI18nGuardUsedKeys)...)

	// 词条出厂值在 public/lang（go:embed 进 pkg/i18n）；结构快照不再承载词条。
	seed, err := lang.Load()
	if err != nil {
		t.Fatalf("加载内嵌词条种子失败：%v", err)
	}
	seededSet := map[string]bool{}
	for _, e := range seed.Entries(lang.LangZhCN) {
		if mailI18nGuardSeededKeyShape.MatchString(e.Key) {
			seededSet[e.Key] = true
		}
	}
	seeded := make([]string, 0, len(seededSet))
	for key := range seededSet {
		seeded = append(seeded, key)
	}
	sort.Strings(seeded)

	if len(used) < mailI18nGuardMinUsedKeys {
		t.Fatalf("取词侧只扫到 %d 个键（阈值 %d）：扫描范围或后缀过滤出错了，守卫会空转",
			len(used), mailI18nGuardMinUsedKeys)
	}

	var missing []string
	for _, key := range used {
		if !seededSet[key] {
			missing = append(missing, key)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		t.Errorf("以下 %d 个邮件词条键在模板/模块代码里用了，但 public/lang 里没有种值：\n  %s",
			len(missing), strings.Join(missing, "\n  "))
	}
	t.Logf("扫描完成：取词侧 %d 个键，种值侧 %d 个键", len(used), len(seeded))
}

func TestMailI18nKeyGuardIsNotVacuous(t *testing.T) {
	const usedSample = `
		<h1>{{ t("mlAccHeading", "发信账号") }}</h1>
		<p>{{ t("mlNeverSeeded", "只有兜底") }}</p>
	`
	const seededSample = `
		INSERT INTO sys_i18n (item_key, lang, item_value) VALUES
		('mlAccHeading', 'zh-CN', '发信账号');
	`

	usedKeys := mailI18nGuardUsedKeys(usedSample)
	if len(usedKeys) != 2 {
		t.Fatalf("取词侧样本应抽出 2 个键，实际 %v", usedKeys)
	}
	seededKeys := mailI18nGuardSeededKeys(seededSample)
	if len(seededKeys) != 1 || seededKeys[0] != "mlAccHeading" {
		t.Fatalf("种值侧样本应抽出 1 个键，实际 %v", seededKeys)
	}

	seededSet := map[string]bool{}
	for _, key := range seededKeys {
		seededSet[key] = true
	}
	if !seededSet["mlAccHeading"] {
		t.Error("已种值的键被判成缺失：抽取逻辑错了")
	}
	if seededSet["mlNeverSeeded"] {
		t.Error("人造键被判成已种值：差集判据失效，守卫会永远通过")
	}
}

var mailI18nMigratedFallbacks = map[string]string{
	"mlCtsNoneYet":   "还没有联系人",
	"mlCampBack":     "返回群发活动",
	"mlAutoBulkDelQ": "删除选中的流程？进行中的实例会先停止。",
	"mlCampEmptyAct": "回群发活动页启动",
}

var mailI18nGuardFallbackRe = regexp.MustCompile(`\bt\s*\(\s*"(ml[A-Z][A-Za-z0-9]*)"\s*,\s*"([^"]*)"`)

func mailI18nGuardFallbackPairs(src string) map[string][]string {
	out := map[string][]string{}
	for _, m := range mailI18nGuardFallbackRe.FindAllStringSubmatch(src, -1) {
		key, fallback := m[1], m[2]
		found := false
		for _, existed := range out[key] {
			if existed == fallback {
				found = true
				break
			}
		}
		if !found {
			out[key] = append(out[key], fallback)
		}
	}
	return out
}

func TestMailI18nTemplateFallbackMatchesMigratedValue(t *testing.T) {
	pairs := map[string][]string{}
	files := 0
	err := filepath.WalkDir(filepath.Join(mailI18nGuardProjectRoot, mailI18nGuardTemplateDir),
		func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() || filepath.Ext(path) != ".html" {
				return nil
			}
			src, err := mailI18nGuardSource(path)
			if err != nil {
				return err
			}
			files++
			for key, fallbacks := range mailI18nGuardFallbackPairs(src) {
				for _, fallback := range fallbacks {
					seen := false
					for _, existed := range pairs[key] {
						if existed == fallback {
							seen = true
							break
						}
					}
					if !seen {
						pairs[key] = append(pairs[key], fallback)
					}
				}
			}
			return nil
		})
	if err != nil {
		t.Fatalf("遍历模板目录失败: %v", err)
	}
	if files == 0 {
		t.Fatal("没有扫到任何模板文件（守卫会空转）")
	}

	checked := 0
	for key, want := range mailI18nMigratedFallbacks {
		got, ok := pairs[key]
		if !ok {
			t.Errorf("%s 在模板里没有取词调用（迁移改了文案，页面却不再引用这个键）", key)
			continue
		}
		if len(got) > 1 {
			t.Errorf("%s 在模板里出现多种 fallback：%q（同一键两处文案不同）", key, got)
			continue
		}
		if got[0] != want {
			t.Errorf("%s 的模板 fallback = %q，期望 %q（迁移已统一过，模板漂回去了）", key, got[0], want)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("白名单里的键一个都没校验到：守卫空转")
	}
	t.Logf("校验了 %d 个迁移统一过的键（扫描 %d 个模板）", checked, files)
}

func TestMailI18nFallbackGuardIsNotVacuous(t *testing.T) {
	pairs := mailI18nGuardFallbackPairs(
		`{{ t("mlCampBack", "返回营销页") }}` + "\n" +
			`{{ t("mlCampEmptyAct", "回营销页启动群发") }}`)

	if got := pairs["mlCampBack"]; len(got) != 1 || got[0] != "返回营销页" {
		t.Fatalf("抽取结果 = %v，期望一条「返回营销页」", got)
	}
	if got := pairs["mlCampEmptyAct"]; len(got) != 1 || got[0] != "回营销页启动群发" {
		t.Fatalf("tr 形态抽取结果 = %v，期望一条「回营销页启动群发」", got)
	}
	if pairs["mlCampBack"][0] == mailI18nMigratedFallbacks["mlCampBack"] {
		t.Error("旧文案被人造样本判成合法值：比对判据失效")
	}
}

func TestMailI18nFallbackGuardExpandsNativeDirectives(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.html")
	const source = `<p t="mlCtsNoneYet">还没有联系人</p>
 <button type="submit" class="btn btn-sm btn-danger" t:data-confirm="mlAutoBulkDelQ|错误确认文案">删除</button>
 <span>{{ t("mlCtsNoneYet", "另一条兜底") }}</span>`
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	expanded, err := mailI18nGuardSource(path)
	if err != nil {
		t.Fatal(err)
	}
	pairs := mailI18nGuardFallbackPairs(expanded)
	if got := pairs["mlCtsNoneYet"]; len(got) != 2 || got[0] != "还没有联系人" || got[1] != "另一条兜底" {
		t.Fatalf("指令与直接调用的兜底冲突未识别 %v", got)
	}
	if got := pairs["mlAutoBulkDelQ"]; len(got) != 1 || got[0] != "错误确认文案" {
		t.Fatalf("确认属性的错误兜底未识别 %v", got)
	}
}
