package main

import (
	"flag"
	"fmt"
	"os"

	"go_wp/internal/tools/writecontracts"
)

func main() {
	check := flag.Bool("check", false, "仅检查生成文件是否与源码一致")
	flag.Parse()
	if err := writecontracts.Run(*check); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
