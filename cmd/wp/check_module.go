package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type moduleCheckStatus string

const (
	modStatusPass    moduleCheckStatus = "pass"
	modStatusWarn    moduleCheckStatus = "warn"
	modStatusMissing moduleCheckStatus = "missing"
)

type moduleCheckItem struct {
	Name     string
	Required bool
	Status   moduleCheckStatus
	Detail   string
}

type moduleCheckReport struct {
	Module string
	Items  []moduleCheckItem
}

func (r moduleCheckReport) counts() (pass, warn, missing int) {
	for _, item := range r.Items {
		switch item.Status {
		case modStatusPass:
			pass++
		case modStatusWarn:
			warn++
		case modStatusMissing:
			missing++
		}
	}
	return pass, warn, missing
}

func (r moduleCheckReport) exitCode() int {
	_, _, missing := r.counts()
	if missing > 0 {
		return 1
	}
	return 0
}

func (d *dispatcher) runCheckModule(_ context.Context, args []string) int {
	fs := flag.NewFlagSet("check:module", flag.ContinueOnError)
	fs.SetOutput(d.stderr)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(d.stderr, "用法：go run ./cmd/wp check:module <name>")
		return 2
	}
	module := strings.TrimSpace(fs.Arg(0))
	if !existingModuleRe.MatchString(module) {
		fmt.Fprintf(d.stderr, "模块名 %q 非法：小写字母开头，仅含小写字母、数字或下划线\n", module)
		return 2
	}

	report := checkModuleWiring(d.root, module)
	fmt.Fprintf(d.stdout, "模块接线体检：%s\n", report.Module)
	for _, item := range report.Items {
		tag := "必需"
		if !item.Required {
			tag = "建议"
		}
		fmt.Fprintf(d.stdout, "  [%-7s] (%s) %-36s %s\n", item.Status, tag, item.Name, item.Detail)
	}
	pass, warn, missing := report.counts()
	fmt.Fprintf(d.stdout, "汇总：pass=%d warn=%d missing=%d\n", pass, warn, missing)
	return report.exitCode()
}

// checkModuleWiring 对单个业务模块执行目录、manifest、双语词条、路由接线与 SQL 种子前缀检查。
func checkModuleWiring(root, module string) moduleCheckReport {
	report := moduleCheckReport{Module: module}

	modRel := filepath.ToSlash(filepath.Join("internal/module", module))
	report.Items = append(report.Items, checkPathExists(root, "module_dir", modRel, true, true))

	manifestRel := filepath.ToSlash(filepath.Join("internal/module", module, "inbound/http/manifest.go"))
	report.Items = append(report.Items, checkPathExists(root, "manifest", manifestRel, false, true))

	zhRel := filepath.ToSlash(filepath.Join("public/lang/zh-CN", module+".json"))
	report.Items = append(report.Items, checkPathExists(root, "lang_zh_CN", zhRel, false, true))

	enRel := filepath.ToSlash(filepath.Join("public/lang/en-US", module+".json"))
	report.Items = append(report.Items, checkPathExists(root, "lang_en_US", enRel, false, true))

	report.Items = append(report.Items, checkRouterWiring(root, module))

	report.Items = append(report.Items, checkSQLModulePrefix(root, "sql_sys_permission", "public/schema/tables/sys_permission.sql", module))
	report.Items = append(report.Items, checkSQLModulePrefix(root, "sql_sys_casbin_rule", "public/schema/tables/sys_casbin_rule.sql", module))
	report.Items = append(report.Items, checkSQLModulePrefix(root, "sql_sys_menus", "public/schema/tables/sys_menus.sql", module))

	return report
}

func checkPathExists(root, name, rel string, wantDir, required bool) moduleCheckItem {
	full := filepath.Join(root, filepath.FromSlash(rel))
	info, err := os.Stat(full)
	if err != nil {
		status := modStatusMissing
		if !required {
			status = modStatusWarn
		}
		return moduleCheckItem{
			Name:     name,
			Required: required,
			Status:   status,
			Detail:   fmt.Sprintf("缺失：%s", rel),
		}
	}
	if wantDir && !info.IsDir() {
		return moduleCheckItem{
			Name:     name,
			Required: required,
			Status:   modStatusMissing,
			Detail:   fmt.Sprintf("不是目录：%s", rel),
		}
	}
	if !wantDir && info.IsDir() {
		return moduleCheckItem{
			Name:     name,
			Required: required,
			Status:   modStatusMissing,
			Detail:   fmt.Sprintf("期望文件但实际是目录：%s", rel),
		}
	}
	return moduleCheckItem{
		Name:     name,
		Required: required,
		Status:   modStatusPass,
		Detail:   rel,
	}
}

func checkRouterWiring(root, module string) moduleCheckItem {
	routersDir := filepath.Join(root, "internal/routers")
	entries, err := os.ReadDir(routersDir)
	if err != nil {
		return moduleCheckItem{
			Name:     "router_wiring",
			Required: true,
			Status:   modStatusMissing,
			Detail:   fmt.Sprintf("无法读取 internal/routers：%v", err),
		}
	}

	prefix := "go_wp/internal/module/" + module
	re := regexp.MustCompile(`"` + regexp.QuoteMeta(prefix) + `(/|")`)

	var matched []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, readErr := os.ReadFile(filepath.Join(routersDir, name))
		if readErr != nil {
			continue
		}
		if re.Match(data) {
			matched = append(matched, filepath.ToSlash(filepath.Join("internal/routers", name)))
		}
	}
	sort.Strings(matched)
	if len(matched) == 0 {
		return moduleCheckItem{
			Name:     "router_wiring",
			Required: true,
			Status:   modStatusMissing,
			Detail:   fmt.Sprintf("internal/routers/ 下未找到对 %s 的引用", prefix),
		}
	}
	return moduleCheckItem{
		Name:     "router_wiring",
		Required: true,
		Status:   modStatusPass,
		Detail:   fmt.Sprintf("已引用（%d 个文件）：%s", len(matched), strings.Join(matched, ", ")),
	}
}

func checkSQLModulePrefix(root, name, rel, module string) moduleCheckItem {
	full := filepath.Join(root, filepath.FromSlash(rel))
	data, err := os.ReadFile(full)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return moduleCheckItem{
				Name:     name,
				Required: false,
				Status:   modStatusWarn,
				Detail:   fmt.Sprintf("文件不存在：%s", rel),
			}
		}
		return moduleCheckItem{
			Name:     name,
			Required: false,
			Status:   modStatusWarn,
			Detail:   fmt.Sprintf("读取 %s 失败：%v", rel, err),
		}
	}

	modEsc := regexp.QuoteMeta(module)
	// 使用边界匹配避免短模块名（如 ad）误命中长模块名（如 admin）。
	pattern := regexp.MustCompile(
		`'` + modEsc + `:[^']*'` +
			`|'` + modEsc + `'` +
			`|'/api/` + modEsc + `(/|')` +
			`|'/admin/` + modEsc + `(/|')`,
	)
	matches := 0
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "--") {
			continue
		}
		if pattern.MatchString(line) {
			matches++
		}
	}
	if matches == 0 {
		return moduleCheckItem{
			Name:     name,
			Required: false,
			Status:   modStatusWarn,
			Detail:   fmt.Sprintf("%s 未检测到模块 %q 前缀（纯内部模块可忽略）", rel, module),
		}
	}
	return moduleCheckItem{
		Name:     name,
		Required: false,
		Status:   modStatusPass,
		Detail:   fmt.Sprintf("%s 命中 %d 行", rel, matches),
	}
}
