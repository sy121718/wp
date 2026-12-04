package schema

import (
	"regexp"
	"strings"
	"testing"
)

// order.txt 必须恰好覆盖「有系统数据段」的表，且不得指向不存在的表文件：
// 少一张 → 该表系统数据静默不装载；多一张 → 启动时 panic 或读到空段。
func TestOrderCoversEveryDataTable(t *testing.T) {
	files := tableFiles()
	have := map[string]bool{}
	withData := map[string]bool{}
	for _, name := range files {
		table := name[len("tables/") : len(name)-len(".sql")]
		have[table] = true
		if len(dataSectionsOf(table)) > 0 {
			withData[table] = true
		}
	}
	ordered := map[string]bool{}
	for _, table := range order() {
		if !have[table] {
			t.Errorf("order.txt 指向不存在的表：%s", table)
			continue
		}
		if ordered[table] {
			t.Errorf("order.txt 重复登记：%s", table)
		}
		ordered[table] = true
	}
	for table := range withData {
		if !ordered[table] {
			t.Errorf("表 %s 有系统数据但不在 order.txt 里", table)
		}
	}
	for table := range ordered {
		if !withData[table] {
			t.Errorf("order.txt 登记了没有系统数据的表：%s", table)
		}
	}
}

func TestDigestAndVersionAreStable(t *testing.T) {
	first, second := Digest(), Digest()
	if first != second {
		t.Fatalf("摘要不稳定：%s vs %s", first, second)
	}
	if len(first) != 64 {
		t.Fatalf("摘要长度应为 64，实际 %d", len(first))
	}
	if got, want := Version(), "schema-"+first[:8]; got != want {
		t.Fatalf("版本号与摘要不同源：%s vs %s", got, want)
	}
}

func TestI18nShardFilesHaveData(t *testing.T) {
	shards := tableDataFiles("sys_i18n")
	if len(shards) < 5 {
		t.Fatalf("sys_i18n 数据分片过少（实际 %d 个）", len(shards))
	}
	for _, f := range shards {
		if sectionOf(mustRead(f), "data") == "" {
			t.Errorf("分片 %s 缺少 -- @phase data 内容", f)
		}
	}
	if TableDataSQL("sys_i18n") == "" {
		t.Fatal("TableDataSQL(\"sys_i18n\") 不应为空")
	}
}

var i18nSeedRowPattern = regexp.MustCompile(`^\s*\(\s*(\d+)\s*,\s*'((?:''|[^'])*)'\s*,\s*'([^']+)'`)
var i18nSeedFlatKey = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{0,14}$`)

// TestI18nSeedNoDuplicateIDOrKeyLang 同时检查键形态，防止分片复用主键 id 或重复同一 (item_key, lang)，
// 否则 ON CONFLICT DO NOTHING 会在空库初始化时静默跳过后续词条的译文。
func TestI18nSeedNoDuplicateIDOrKeyLang(t *testing.T) {
	type loc struct {
		file string
		line int
		id   string
		key  string
		lang string
	}

	files := append([]string(nil), tableDataFiles("sys_i18n")...)
	files = append(files, "tables/sys_i18n.sql")

	seenID := make(map[string]loc, 14000)
	seenKeyLang := make(map[string]loc, 14000)
	totalRows := 0

	for _, f := range files {
		data := sectionOf(mustRead(f), "data")
		if data == "" {
			continue
		}
		for i, raw := range strings.Split(data, "\n") {
			m := i18nSeedRowPattern.FindStringSubmatch(raw)
			if len(m) != 4 {
				continue
			}
			totalRows++
			cur := loc{file: f, line: i + 1, id: m[1], key: m[2], lang: m[3]}
			if !i18nSeedFlatKey.MatchString(cur.key) {
				t.Errorf("%s:%d sys_i18n 词条 %q 不是扁平短 key", cur.file, cur.line, cur.key)
			}
			if prev, exists := seenID[cur.id]; exists {
				t.Errorf("sys_i18n 主键 id=%s 重复：%s:%d (%s/%s) 与 %s:%d (%s/%s)",
					cur.id, prev.file, prev.line, prev.key, prev.lang, cur.file, cur.line, cur.key, cur.lang)
			} else {
				seenID[cur.id] = cur
			}
			kl := cur.key + "\x00" + cur.lang
			if prev, exists := seenKeyLang[kl]; exists {
				t.Errorf("sys_i18n 词条 (%s, %s) 重复：%s:%d (id=%s) 与 %s:%d (id=%s)",
					cur.key, cur.lang, prev.file, prev.line, prev.id, cur.file, cur.line, cur.id)
			} else {
				seenKeyLang[kl] = cur
			}
		}
	}

	if totalRows < 1000 {
		t.Fatalf("sys_i18n 种子解析行数异常过少（%d），正则可能未匹配", totalRows)
	}
}
