package unit

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"go_wp/public/lang"
)

var enumsFiles = map[string]string{
	"cart":  "internal/module/cart/enums/cart_enums.go",
	"order": "internal/module/order/enums/order_enums.go",
	"user":  "internal/module/user/enums/user_enums.go",
	"mail":  "internal/module/mail/enums/mail_enums.go",

	"workbench": "internal/module/workbench/enums/workbench_enums.go",
}

// keyish 只认承担词条 key 的常量名：状态值与业务码不在此列（它们不是词条）。
var keyish = regexp.MustCompile(`(Key|Err|Msg|Detail|Bulk|Title|Heading|Lbl|Ph|Opt|Action|Prefix|Suffix|Label|Step|Hint|Ask|Verb|Noun|Note)`)

// enumDecl 匹配「常量名 = "ASCII 短串"」：词条 key 的形态与语言无关。
var enumDecl = regexp.MustCompile(`(?m)^\s*(?:const\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=\s*"([A-Za-z][A-Za-z0-9]{0,14})"\s*$`)

func TestEnumsKeysHaveSeedEntries(t *testing.T) {
	root := moduleTestRoot(t)
	seed, err := lang.Load()
	if err != nil {
		t.Fatalf("加载内嵌词条种子失败：%v", err)
	}

	for module, enumsFile := range enumsFiles {
		src, rerr := os.ReadFile(filepath.Join(root, enumsFile))
		if rerr != nil {
			t.Fatalf("读取 %s 的 enums 失败: %v", module, rerr)
		}
		checked := 0
		var missing []string
		for _, m := range enumDecl.FindAllStringSubmatch(string(src), -1) {
			if !keyish.MatchString(m[1]) {
				continue
			}
			checked++
			if _, ok := seed.Lookup(lang.LangZhCN, m[2]); !ok {
				missing = append(missing, m[1]+"="+m[2])
			}
		}
		if checked == 0 {
			t.Fatalf("%s：enums 里没扫到任何词条 key 常量，判据可能已失效", module)
		}
		if len(missing) > 0 {
			sort.Strings(missing)
			t.Errorf("%s：这些常量在出厂词库里没有词条（用户会直接看到 key）：%s",
				module, strings.Join(missing, ", "))
		}
	}
}

func moduleTestRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd 失败: %v", err)
	}
	for i := 0; i < 8; i++ {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		dir = filepath.Dir(dir)
	}
	t.Fatalf("找不到仓库根（从 %s 往上 8 层都没有 go.mod）", dir)
	return ""
}
