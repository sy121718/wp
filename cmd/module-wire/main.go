// Command module-wire 从主路由登记与构造契约生成显式 Go 接线。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"go_wp/internal/tools/modulewire"
)

func main() {
	check := flag.Bool("check", false, "只核对依赖和生成代码，不写文件")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	root, err := os.Getwd()
	if err == nil {
		for {
			_, err = os.Stat(filepath.Join(root, "go.mod"))
			if err == nil || !os.IsNotExist(err) || root == filepath.Dir(root) {
				break
			}
			root = filepath.Dir(root)
		}
	}
	if err == nil {
		err = modulewire.Run(context.Background(), root, *check)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "模块接线失败：", err)
		os.Exit(1)
	}
	fmt.Println("模块接线已核对：internal/routers/wiring_gen.go")
}
