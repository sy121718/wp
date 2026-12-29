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
	"strings"

	"go_wp/internal/tools/moduleroutes"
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

	manifest, err := moduleroutes.ReadManifest(filepath.Join(root, modRel, "http"))
	item := moduleCheckItem{Name: "manifest", Required: true, Status: modStatusPass, Detail: filepath.ToSlash(filepath.Join(modRel, "http", manifest.File))}
	if err != nil {
		item.Status = modStatusMissing
		item.Detail = err.Error()
	} else if manifest.Name != module {
		item.Status = modStatusMissing
		item.Detail = fmt.Sprintf("Manifest.Name %q 与模块目录 %q 不一致", manifest.Name, module)
	}
	report.Items = append(report.Items, item)
	shards := manifest.I18nShards
	if err != nil {
		shards = []string{module}
	}
	for _, shard := range shards {
		for _, lang := range []string{"zh-CN", "en-US"} {
			rel := filepath.ToSlash(filepath.Join("public/lang", lang, shard+".json"))
			report.Items = append(report.Items, checkPathExists(root, "lang_"+strings.ReplaceAll(lang, "-", "_"), rel, false, true))
		}
	}

	report.Items = append(report.Items, checkRouterWiring(root, module))

	report.Items = append(report.Items, checkSQLModulePrefix(root, "sql_sys_resource", "public/schema/tables/sys_resource.sql", module))
	report.Items = append(report.Items, checkSQLModulePrefix(root, "sql_sys_casbin_rule", "public/schema/tables/sys_casbin_rule.sql", module))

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
	item := moduleCheckItem{Name: "router_wiring", Required: true, Status: modStatusMissing}
	names, err := moduleroutes.Registered(root)
	if err != nil {
		item.Detail = err.Error()
		return item
	}
	if !names[module] {
		item.Detail = fmt.Sprintf("%s 未登记模块 %s", moduleroutes.File, module)
		return item
	}
	item.Status = modStatusPass
	item.Detail = moduleroutes.File
	return item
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
