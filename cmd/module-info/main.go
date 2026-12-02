// Command module-info 打印模块自包含声明（T38 阶段 2）。
//
// 用法：
//
//	go run ./cmd/module-info                 # 汇总：模块 → 表 / 词条分片 / 扩展
//	go run ./cmd/module-info -files          # 逐行输出关联文件路径（供裁剪脚本）
//	go run ./cmd/module-info -module fx      # 只看一个模块
//
// 显式清单、无反射：新增模块在下方 slices 里登记它的 Manifest。
package main

import (
	"flag"
	"fmt"
	"os"
	"sort"

	fxhttp "go_wp/internal/module/fx/inbound/http"
	inventoryhttp "go_wp/internal/module/inventory/inbound/http"
	masterdatahttp "go_wp/internal/module/masterdata/inbound/http"
	"go_wp/pkg/modulekit"
)

func main() {
	module := flag.String("module", "", "只列指定模块")
	files := flag.Bool("files", false, "逐行输出关联表/词条分片文件路径")
	flag.Parse()

	manifests := []modulekit.Manifest{
		inventoryhttp.Manifest(),
		fxhttp.Manifest(),
		masterdatahttp.Manifest(),
	}
	if err := modulekit.Validate(manifests); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	sort.Slice(manifests, func(i, j int) bool { return manifests[i].Name < manifests[j].Name })

	matched := 0
	for _, m := range manifests {
		if *module != "" && m.Name != *module {
			continue
		}
		matched++
		if *files {
			for _, table := range m.Tables {
				fmt.Println("public/schema/tables/" + table + ".sql")
			}
			for _, shard := range m.I18nShards {
				fmt.Println("public/schema/tables/sys_i18n/" + shard + ".sql")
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
