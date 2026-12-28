package templates

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// 行资格、批次与当前版本由服务批量绑定。允许静态统计桶、筛选选项和展示用索引。
var rowFactLookup = regexp.MustCompile(`(?i)\bSKULines\s*\[\s*0\s*\]|(?:\b(?:BatchSummaries|Versions|DetailAllowed|CreatedViaLabels)|[.]StatusLabels)\s*\[\s*\.?\w+\s*\.\s*(?:ID|CreatedVia|Status)\s*\]`)
var hardcodedAmount = regexp.MustCompile(`[¥￥]\s*\{\{\s*(?:fixed|money)\(|\bmoney\([^{}]*?,\s*["'][¥￥]["']\s*\)|\bcpnDiscountYuan\b`)
var rowFactComments = regexp.MustCompile(`(?s)\{\*.*?\*\}`)

func TestAdminRowFacts(t *testing.T) {
	for _, s := range []string{`v.SKULines[0]`, `.DetailAllowed[o.ID]`, `.Versions [ c.ID ]`, `batchSummaries[row.ID]`, `.CreatedViaLabels[o.CreatedVia]`, `.StatusLabels[row.Status]`} {
		if !rowFactLookup.MatchString(s) {
			t.Errorf("漏检业务关联 %s", s)
		}
	}
	for _, s := range []string{`row.BatchSummary`, `.Counts["approved"]`, `.CreatedViaLabels[cv]`, `p.Images[0]`, `statusLabels[tab.Value]`} {
		if rowFactLookup.MatchString(s) {
			t.Errorf("误判显示索引 %s", s)
		}
	}
	for _, s := range []string{`¥{{ fixed(row.Price,2) }}`, `money(price,"¥")`, `t("cpnDiscountYuan", "{value} 元")`} {
		if !hardcodedAmount.MatchString(s) {
			t.Errorf("漏检固定币种 %s", s)
		}
	}
	err := filepath.WalkDir("admin", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || filepath.Ext(path) != ".html" {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		b = rowFactComments.ReplaceAll(b, nil)
		if match := rowFactLookup.Find(b); match != nil {
			t.Errorf("%s 按行查表 %s，应由服务批量绑定", path, match)
		}
		if match := hardcodedAmount.Find(b); match != nil {
			t.Errorf("%s 金额固定币种 %s，应使用对应金额的币种", path, match)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
