package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strings"

	"go_wp/internal/tools/modulewire"
)

const depsUsage = "deps <module> [--used-by]"

// 模块名和 --used-by 可交换顺序，避免漏掉模块名后面的未知选项。
func parseDeps(args []string) (name string, usedBy bool, err error) {
	for _, arg := range args {
		switch arg {
		case "-h", "-help", "--help":
			return "", false, flag.ErrHelp
		case "-used-by", "--used-by":
			usedBy = true
		default:
			if strings.HasPrefix(arg, "-") {
				return "", false, fmt.Errorf("未知选项 %q", arg)
			}
			if !existingModuleRe.MatchString(arg) {
				return "", false, fmt.Errorf("模块名 %q 非法", arg)
			}
			if name != "" {
				return "", false, errors.New("一次只能查询一个模块")
			}
			name = arg
		}
	}
	if name == "" {
		return "", false, errors.New("请指定模块名")
	}
	return name, usedBy, nil
}

func (d *dispatcher) runDeps(ctx context.Context, args []string) int {
	name, usedBy, err := parseDeps(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(d.stdout, "用法：go run ./cmd/wp", depsUsage)
		fmt.Fprintln(d.stdout, "查看模块依赖，例如 wp deps customer。加 --used-by 查看哪些模块依赖它，例如 wp deps order --used-by。")
		return 0
	}
	if err != nil {
		fmt.Fprintf(d.stderr, "%v\n用法：go run ./cmd/wp %s\n", err, depsUsage)
		return 2
	}
	report, err := modulewire.Dependencies(ctx, d.root, name, usedBy)
	if err != nil {
		fmt.Fprintf(d.stderr, "查询模块 %s 的依赖失败：%v\n", name, err)
		return 1
	}
	if _, err := fmt.Fprintln(d.stdout, strings.TrimSuffix(report, "\n")); err != nil {
		fmt.Fprintf(d.stderr, "输出模块 %s 的依赖失败：%v\n", name, err)
		return 1
	}
	return 0
}
