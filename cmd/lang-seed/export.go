package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/database/sqlsplit"

	"go_wp/public/lang"
)

// 本文件是「改动前 schema 数据段 -> public/lang JSON」的一次性转换。
//
// 源是改动前的 public/schema/tables/sys_i18n.sql 与 tables/sys_i18n/*.sql，
// 不是任何已运营库：运营库里可能已经有自定义译文，反向导出会把运营值写成出厂值。
// 转换完成后这两个源删除，--from-schema 会因源缺失明确失败；日常运维只走
// --check / --accept / --classify / --verify。

var insertRe = regexp.MustCompile(`(?is)^\s*INSERT\s+INTO\s+(?:public\.)?sys_i18n\s*(?:\(([^)]*)\))?\s*VALUES\s*(.*)$`)

type rawRow struct {
	Key      string
	Lang     string
	Value    string
	HTTPCode int
	Category string
	Remark   string
}

// exportFromSchema 解析改动前的 SQL 数据段并写出 JSON。
func exportFromSchema(schemaDir, outDir string) error {
	mainFile := filepath.Join(schemaDir, "tables", "sys_i18n.sql")
	shardDir := filepath.Join(schemaDir, "tables", "sys_i18n")

	shards := map[string]struct{}{}
	entries, err := os.ReadDir(shardDir)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("改动前的词条分片目录 %s 不存在：一次性转换已经完成，本仓库不再保留 --from-schema 的源", shardDir)
		}
		return fmt.Errorf("读取词条分片目录失败: %w", err)
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			shards[strings.TrimSuffix(e.Name(), ".sql")] = struct{}{}
		}
	}
	if len(shards) == 0 {
		return fmt.Errorf("改动前的词条分片目录 %s 是空的：一次性转换已经完成", shardDir)
	}

	groups := make(map[string]map[string]map[string]lang.Entry) // lang -> module -> key -> entry
	put := func(module string, row rawRow) {
		if groups[row.Lang] == nil {
			groups[row.Lang] = make(map[string]map[string]lang.Entry)
		}
		if groups[row.Lang][module] == nil {
			groups[row.Lang][module] = make(map[string]lang.Entry)
		}
		groups[row.Lang][module][row.Key] = lang.Entry{
			Key:      row.Key,
			Value:    row.Value,
			Scope:    lang.ClassifyScope(row.Key, row.Category, row.Remark),
			HTTPCode: row.HTTPCode,
			Category: row.Category,
			Remark:   row.Remark,
		}
	}

	if err := readSQLFile(mainFile, "", shards, put); err != nil {
		return err
	}
	for module := range shards {
		if err := readSQLFile(filepath.Join(shardDir, module+".sql"), module, shards, put); err != nil {
			return err
		}
	}

	langs := make([]string, 0, len(groups))
	for l := range groups {
		langs = append(langs, l)
	}
	sort.Strings(langs)

	written := 0
	for _, l := range langs {
		dir := filepath.Join(outDir, l)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("创建 %s 失败: %w", dir, err)
		}
		modules := make([]string, 0, len(groups[l]))
		for m := range groups[l] {
			modules = append(modules, m)
		}
		sort.Strings(modules)
		for _, m := range modules {
			f := lang.File{Module: m, Lang: l}
			for _, e := range groups[l][m] {
				f.Entries = append(f.Entries, e)
			}
			sort.Slice(f.Entries, func(i, j int) bool { return f.Entries[i].Key < f.Entries[j].Key })
			if err := writeJSON(filepath.Join(dir, m+".json"), f); err != nil {
				return err
			}
			written++
		}
	}
	fmt.Printf("已写出 %d 个词库文件到 %s\n", written, outDir)
	return nil
}

func writeJSON(path string, f lang.File) error {
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 %s 失败: %w", path, err)
	}
	data = append(data, 10)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("写出 %s 失败: %w", path, err)
	}
	return nil
}

// readSQLFile 读一个表文件的 data 段。module 为空表示主表：条目按 category 归组，
// category 有同名分片时并入该分片，否则成为独立分组（如 correction）。
func readSQLFile(path, module string, shards map[string]struct{}, put func(string, rawRow)) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("读取 %s 失败: %w", path, err)
	}
	section := dataSection(string(data))
	if strings.TrimSpace(section) == "" {
		return nil
	}
	for _, stmt := range sqlsplit.Split(section) {
		m := insertRe.FindStringSubmatch(stmt)
		if m == nil {
			continue
		}
		columns := parseColumns(m[1])
		for _, fields := range parseTuples(m[2]) {
			row, ok := rowOf(columns, fields)
			if !ok {
				fmt.Fprintf(os.Stderr, "跳过无法解析的词条行（%s）：字段数 %d\n", filepath.Base(path), len(fields))
				continue
			}
			target := module
			if target == "" {
				target = row.Category
				if target == "" {
					target = "common"
				}
			}
			put(target, row)
		}
	}
	return nil
}

func dataSection(sqlText string) string {
	var b strings.Builder
	active := false
	for _, line := range strings.Split(sqlText, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "-- @phase ") {
			active = t == "-- @phase data"
			continue
		}
		if active {
			b.WriteString(line)
			b.WriteString("\n")
		}
	}
	return b.String()
}

func parseColumns(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		out = append(out, strings.Trim(strings.TrimSpace(p), "\""))
	}
	return out
}

// parseTuples 切出 VALUES 后面的顶层元组。
func parseTuples(body string) [][]string {
	var out [][]string
	depth := 0
	var cur strings.Builder
	inStr := false
	for i := 0; i < len(body); i++ {
		ch := body[i]
		if inStr {
			cur.WriteByte(ch)
			if ch == '\'' {
				if i+1 < len(body) && body[i+1] == '\'' {
					cur.WriteByte(body[i+1])
					i++
					continue
				}
				inStr = false
			}
			continue
		}
		switch ch {
		case '\'':
			inStr = true
			cur.WriteByte(ch)
		case '(':
			depth++
			if depth == 1 {
				cur.Reset()
				continue
			}
			cur.WriteByte(ch)
		case ')':
			depth--
			if depth == 0 {
				out = append(out, splitFields(cur.String()))
				cur.Reset()
				continue
			}
			cur.WriteByte(ch)
		case ';':
			if depth == 0 {
				return out
			}
			cur.WriteByte(ch)
		default:
			if depth >= 1 {
				cur.WriteByte(ch)
			}
		}
	}
	return out
}

func splitFields(row string) []string {
	var out []string
	var cur strings.Builder
	inStr := false
	depth := 0
	for i := 0; i < len(row); i++ {
		ch := row[i]
		if inStr {
			cur.WriteByte(ch)
			if ch == '\'' {
				if i+1 < len(row) && row[i+1] == '\'' {
					cur.WriteByte(row[i+1])
					i++
					continue
				}
				inStr = false
			}
			continue
		}
		switch ch {
		case '\'':
			inStr = true
			cur.WriteByte(ch)
		case '(':
			depth++
			cur.WriteByte(ch)
		case ')':
			depth--
			cur.WriteByte(ch)
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(cur.String()))
				cur.Reset()
				continue
			}
			cur.WriteByte(ch)
		default:
			cur.WriteByte(ch)
		}
	}
	if s := strings.TrimSpace(cur.String()); s != "" {
		out = append(out, s)
	}
	return out
}

func rowOf(columns, fields []string) (rawRow, bool) {
	at := func(name string, fallback int) string {
		if columns != nil {
			for i, c := range columns {
				if c == name && i < len(fields) {
					return fields[i]
				}
			}
			return "NULL"
		}
		if fallback < len(fields) {
			return fields[fallback]
		}
		return "NULL"
	}
	key := unquote(at("item_key", 1))
	langCode := unquote(at("lang", 2))
	value := unquote(at("item_value", 3))
	if key == "" || langCode == "" {
		return rawRow{}, false
	}
	code := 200
	if raw := at("http_code", 4); raw != "NULL" && raw != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil {
			code = n
		}
	}
	return rawRow{
		Key:      key,
		Lang:     langCode,
		Value:    value,
		HTTPCode: code,
		Category: nullable(unquote(at("category", 8))),
		Remark:   nullable(unquote(at("remark", 9))),
	}, true
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'")
	}
	return s
}

func nullable(s string) string {
	if s == "NULL" {
		return ""
	}
	return s
}
