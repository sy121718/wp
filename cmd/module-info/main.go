// Command module-info 打印模块自包含声明与套件裁剪清单（T38 阶段 2/3）。
//
// 用法：
//
//	go run ./cmd/module-info                    # 全部模块汇总
//	go run ./cmd/module-info -files             # 逐行输出选中的表/词条分片路径
//	go run ./cmd/module-info -module fx         # 只看一个模块
//	go run ./cmd/module-info -suite commerce    # 核心 + commerce 套件的裁剪清单
//	go run ./cmd/module-info -list-suites       # 列出可选套件
//	go run ./cmd/module-info -check             # 校验全部模块与每个套件的清单
//
// 清单来自组合根 internal/routers 的显式列表（无反射）；核心模块恒选中。
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"go_wp/internal/routers"
	"go_wp/pkg/modulekit"
)

func main() {
	module := flag.String("module", "", "只列指定模块")
	files := flag.Bool("files", false, "逐行输出关联表/词条分片文件路径")
	suitesFlag := flag.String("suite", "", "启用的套件（逗号分隔），如 commerce,mail")
	listSuites := flag.Bool("list-suites", false, "列出可选套件")
	check := flag.Bool("check", false, "校验全部模块与每个套件的清单")
	flag.Parse()

	manifests := routers.ModuleManifests()
	if err := modulekit.Validate(manifests); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *listSuites {
		for _, s := range routers.ModuleSuites() {
			fmt.Printf("%s\t%s\n", s.Name, strings.Join(s.Modules, ","))
		}
		return
	}
	if *check {
		for _, s := range routers.ModuleSuites() {
			if _, err := routers.ModulePlan(s.Name); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		}
		if _, err := routers.ModulePlan(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("OK：%d 个模块、%d 个套件\n", len(manifests), len(routers.ModuleSuites()))
		return
	}

	var selected []modulekit.Manifest
	if strings.TrimSpace(*suitesFlag) != "" {
		plan, err := routers.ModulePlan(splitCSV(*suitesFlag)...)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		selected = plan.Modules
	} else {
		selected = manifests
	}

	matched := 0
	for _, m := range selected {
		if *module != "" && m.Name != *module {
			continue
		}
		matched++
		if *files {
			for _, table := range m.Tables {
				fmt.Println("public/schema/tables/" + table + ".sql")
			}
			for _, shard := range m.I18nShards {
				fmt.Println("public/lang/zh-CN/" + shard + ".json")
				fmt.Println("public/lang/en-US/" + shard + ".json")
			}
			continue
		}
		fmt.Printf("%s\ttables=%d\tshards=%d\tentities=%d\tsources=%d\n",
			m.Name, len(m.Tables), len(m.I18nShards), len(m.EntityTypes), len(m.BuilderSources))
	}
	if matched == 0 {
		fmt.Fprintf(os.Stderr, "没有登记模块 %q\n", *module)
		os.Exit(2)
	}
}

func splitCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	return out
}
