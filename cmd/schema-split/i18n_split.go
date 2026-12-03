package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type i18nTuple struct {
	id     int64
	raw    string
	fields []string
}

var setvalStmtPattern = regexp.MustCompile(`(?s)SELECT\s+pg_catalog\.setval\([^;]+\);`)

var knownI18nModules = map[string]bool{
	"product": true, "order": true, "mail": true, "user": true, "ai": true,
	"cart": true, "webhook": true, "fx": true, "inventory": true, "purchase": true,
	"membership": true, "page": true, "content": true, "media": true, "seo": true,
	"analytics": true, "comment": true, "block": true, "project": true,
	"navigation": true, "admin": true, "sysconfig": true, "workbench": true,
	"builder": true, "masterdata": true, "contenttemplate": true, "knowledge": true,
	"skill": true, "artifact": true, "publication": true, "blueprint": true,
	"build": true, "i18n": true,
}

var tplModuleMap = map[string]string{
	"mail": "mail", "mail_marketing": "mail", "mail_campaign": "mail",
	"mail_automation": "mail", "mail_automation_run": "mail", "mail_contacts": "mail",
	"order": "order", "orders": "order", "order_new": "order", "returns": "order",
	"coupons": "order", "carriers": "order",
	"product": "product", "products": "product", "product_detail": "product",
	"product_pricing": "product", "product_detail_template": "product",
	"inventory": "inventory", "inventory_stock_skus": "inventory",
	"inventory_transfers": "inventory", "inventory_warehouses": "inventory",
	"inventory_purchases": "purchase", "inventory_sources": "purchase", "purchase": "purchase",
	"ai": "ai", "ai_models": "ai", "ai_tasks": "ai",
	"traffic": "analytics", "analytics": "analytics", "seo": "seo",
	"customer": "user", "customers": "user", "customer_detail": "user", "user": "user",
	"membership": "membership",
	"page":       "page", "pages": "page", "page_redirects": "page", "page_translations": "page",
	"block": "block", "blocks": "block",
	"navigation": "navigation", "navigations": "navigation",
	"content": "content", "article": "content", "articles": "content",
	"content_template": "contenttemplate", "contenttemplate": "contenttemplate", "contenttemplates": "contenttemplate",
	"comment": "comment", "comments": "comment",
	"media":      "media",
	"masterdata": "masterdata", "masterdata_changes": "masterdata",
	"project": "project", "projects": "project", "theme_settings": "project",
	"knowledge": "knowledge", "skill": "skill", "webhook": "webhook", "cart": "cart",
	"fx": "fx", "fx_settings": "fx", "fx_rate_form": "fx",
	"settings": "sysconfig", "system": "admin", "administrators": "admin",
	"roles": "admin", "permissions": "admin", "menus": "admin",
	"datarules": "admin", "i18n": "i18n", "dashboard": "admin", "login": "admin",
	"audit": "admin", "setup": "admin",
}

func writeShardedI18nTable(o opts, sections map[string][]string, data string) (bool, error) {
	var b strings.Builder
	b.WriteString("-- table: sys_i18n（由 cmd/schema-split 生成；结构在主文件，数据按模块分片在 tables/sys_i18n/）\n")
	writePhase := func(name string, parts []string) {
		if len(parts) == 0 {
			return
		}
		fmt.Fprintf(&b, "\n-- @phase %s\n%s\n", name, strings.Join(parts, "\n\n"))
	}
	for _, phase := range []string{"pre", "ddl", "constr", "idx", "fk", "comment"} {
		writePhase(phase, sections[phase])
	}

	if m := setvalStmtPattern.FindString(data); m != "" {
		fmt.Fprintf(&b, "\n-- @phase data\n%s\n", m)
	}
	mainPath := filepath.Join(o.out, "tables", "sys_i18n.sql")
	if err := os.WriteFile(mainPath, []byte(b.String()), 0o644); err != nil {
		return false, err
	}

	shardsDir := filepath.Join(o.out, "tables", "sys_i18n")
	if err := os.MkdirAll(shardsDir, 0o755); err != nil {
		return false, err
	}
	if entries, err := os.ReadDir(shardsDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
				_ = os.Remove(filepath.Join(shardsDir, e.Name()))
			}
		}
	}

	tuples := parseI18nTuples(data)
	byMod := map[string][]i18nTuple{}
	seenID := map[int64]bool{}
	seenKL := map[string]bool{}
	for _, tp := range tuples {
		if len(tp.fields) < 10 {
			continue
		}
		kl := tp.fields[1] + "\x00" + tp.fields[2]
		if seenKL[kl] {
			continue
		}
		if seenID[tp.id] {
			if tp.fields[1] == "trCreate" {
				seenKL[kl] = true
				byMod["inventory"] = append(byMod["inventory"], tp)
			}
			continue
		}
		seenID[tp.id] = true
		seenKL[kl] = true
		mod := classifyI18nModule(tp.fields)
		byMod[mod] = append(byMod[mod], tp)
	}

	mods := make([]string, 0, len(byMod))
	for m := range byMod {
		mods = append(mods, m)
	}
	sort.Strings(mods)

	for _, mod := range mods {
		rows := byMod[mod]
		sort.Slice(rows, func(i, j int) bool { return rows[i].id < rows[j].id })
		var sb strings.Builder
		fmt.Fprintf(&sb, "-- table: sys_i18n（模块：%s；由 cmd/schema-split 生成）\n\n-- @phase data\n", mod)
		for i := 0; i < len(rows); i += 100 {
			end := i + 100
			if end > len(rows) {
				end = len(rows)
			}
			sb.WriteString("INSERT INTO public.sys_i18n VALUES\n")
			for j := i; j < end; j++ {
				if j > i {
					sb.WriteString(",\n")
				}
				sb.WriteString("\t")
				sb.WriteString(rows[j].raw)
			}
			sb.WriteString("\nON CONFLICT DO NOTHING;\n")
			if end < len(rows) {
				sb.WriteString("\n")
			}
		}
		if err := os.WriteFile(filepath.Join(shardsDir, mod+".sql"), []byte(sb.String()), 0o644); err != nil {
			return false, err
		}
	}
	return len(tuples) > 0, nil
}

func parseI18nTuples(sql string) []i18nTuple {
	var out []i18nTuple
	i, n := 0, len(sql)
	for {
		idx := strings.Index(sql[i:], "INSERT INTO")
		if idx < 0 {
			break
		}
		viRel := strings.Index(sql[i+idx:], "VALUES")
		if viRel < 0 {
			break
		}
		p := i + idx + viRel + len("VALUES")
		for p < n {
			for p < n && (sql[p] == ' ' || sql[p] == '\t' || sql[p] == '\r' || sql[p] == '\n' || sql[p] == ',') {
				p++
			}
			if p >= n || sql[p] != '(' {
				break
			}
			start := p
			p++
			inStr := false
			var fields []string
			var cur strings.Builder
			for p < n {
				ch := sql[p]
				if inStr {
					if ch == '\'' {
						if p+1 < n && sql[p+1] == '\'' {
							cur.WriteByte('\'')
							p += 2
							continue
						}
						inStr = false
					} else {
						cur.WriteByte(ch)
					}
					p++
				} else {
					if ch == '\'' {
						inStr = true
						p++
					} else if ch == ',' {
						fields = append(fields, strings.TrimSpace(cur.String()))
						cur.Reset()
						p++
					} else if ch == ')' {
						fields = append(fields, strings.TrimSpace(cur.String()))
						p++
						var id int64
						if len(fields) > 0 {
							id, _ = strconv.ParseInt(fields[0], 10, 64)
						}
						out = append(out, i18nTuple{id: id, raw: sql[start:p], fields: fields})
						break
					} else {
						cur.WriteByte(ch)
						p++
					}
				}
			}
		}
		i = p
	}
	return out
}

func classifyI18nModule(fields []string) string {
	key := fields[1]
	cat := fields[8]
	if cat == "NULL" {
		cat = ""
	}
	rem := fields[9]
	if rem == "NULL" {
		rem = ""
	}

	if strings.HasPrefix(rem, "internal/module/") {
		parts := strings.Split(rem, "/")
		if len(parts) >= 3 && knownI18nModules[parts[2]] {
			return parts[2]
		}
	}
	if strings.HasPrefix(rem, "pkg/builder") || strings.HasPrefix(rem, "internal/builder") {
		return "builder"
	}
	if strings.HasPrefix(rem, "internal/module/workbench") || strings.HasPrefix(rem, "internal/templates/workbench") {
		return "workbench"
	}
	if strings.HasPrefix(rem, "internal/templates/admin/") {
		parts := strings.Split(rem, "/")
		if len(parts) >= 4 {
			if m := matchTplSegment(strings.TrimSuffix(parts[3], ".html")); m != "" {
				return m
			}
		}
	}
	if strings.HasPrefix(rem, "admin/") {
		seg := strings.TrimPrefix(rem, "admin/")
		if strings.HasSuffix(seg, ".html") {
			seg = strings.TrimSuffix(seg, ".html")
		} else {
			seg = strings.Split(seg, "/")[0]
		}
		if m := matchTplSegment(seg); m != "" {
			return m
		}
	}
	if strings.Contains(rem, "sys_menus") && strings.HasPrefix(key, "tr") {
		return "inventory"
	}
	if strings.HasPrefix(rem, "pkg/") {
		parts := strings.Split(rem, "/")
		if len(parts) >= 2 && knownI18nModules[parts[1]] {
			return parts[1]
		}
		return "common"
	}

	if strings.HasPrefix(key, "admin.") {
		parts := strings.Split(key, ".")
		if len(parts) >= 2 {
			if m := matchTplSegment(parts[1]); m != "" {
				return m
			}
		}
	}
	low := strings.ToLower(key)
	switch {
	case strings.HasPrefix(low, "errfx") || strings.HasPrefix(low, "fx"):
		return "fx"
	case strings.HasPrefix(low, "trf") || strings.HasPrefix(low, "kw") || strings.HasPrefix(low, "crawl"):
		return "analytics"
	case len(key) > 2 && strings.HasPrefix(low, "ai") && key[2] >= 'A' && key[2] <= 'Z':
		return "ai"
	case strings.HasPrefix(low, "mail"):
		return "mail"
	case strings.HasPrefix(low, "inv") || strings.HasPrefix(low, "wh"):
		return "inventory"
	case strings.HasPrefix(low, "wb") || strings.HasPrefix(low, "builder") || strings.HasPrefix(low, "editor"):
		return "builder"
	case strings.HasPrefix(low, "err") && knownI18nModules[cat]:
		return cat
	}
	if knownI18nModules[cat] {
		return cat
	}
	return "common"
}

func matchTplSegment(seg string) string {
	if m, ok := tplModuleMap[seg]; ok {
		return m
	}
	for k, v := range tplModuleMap {
		if strings.HasPrefix(seg, k+"_") {
			return v
		}
	}
	return ""
}
