package main

import (
	"flag"
	"log"
)

func main() {
	var opts options
	flag.StringVar(&opts.configPath, "config", "config.yaml", "配置文件路径")
	flag.StringVar(&opts.project, "project", "", "只巡检单个工程（空 = 全部工程）")
	flag.IntVar(&opts.draftDays, "draft-days", 30, "草稿未审超过多少天算过期（0 = 不检查）")
	flag.BoolVar(&opts.jsonOut, "json", false, "以 JSON 输出（供巡检脚本消费）")
	flag.StringVar(&opts.dsn, "dsn", "", "直接给连接串（给了就跳过 config 与组件初始化，适合巡检只读场景）")
	flag.Parse()

	if err := run(opts); err != nil {
		log.Fatalf("l10n 巡检失败: %v", err)
	}
}
