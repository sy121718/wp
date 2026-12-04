// Command lang-seed 维护系统词条种子（第 1/2 层）。
//
// 词条的出厂值只在 public/lang/{zh-CN,en-US}/<module>.json；本命令负责三类事：
//
//	--from-schema   一次性迁移：改动前的 public/schema 词条数据段 -> JSON（转换完成后源删除）
//	--check         校验内嵌种子结构（key 形态、升序、scope、跨语言重复、模块分组）
//	--stats         打印种子规模与 scope 分布
//
// 数据库侧的首次分类、摘要接受与对账见 seed.go。
package main

import (
	"flag"
	"fmt"
	"os"
	"sort"

	"go_wp/public/lang"
)

func main() {
	fromSchema := flag.Bool("from-schema", false, "一次性迁移：从改动前的 schema 数据段导出 public/lang JSON")
	schemaDir := flag.String("schema-dir", "public/schema", "改动前 schema 目录（配合 --from-schema）")
	outDir := flag.String("out", "public/lang", "JSON 输出目录（配合 --from-schema）")
	check := flag.Bool("check", true, "校验内嵌种子结构（默认执行）")
	stats := flag.Bool("stats", false, "打印种子规模")

	accept := flag.Bool("accept", false, "把当前内嵌种子摘要写入 sys_i18n_seed_state（部署显式切换）")
	classify := flag.Bool("classify", false, "首次存量分类（一次性、幂等）")
	verify := flag.Bool("verify", false, "对账：库内词条与内嵌种子")
	backfill := flag.Bool("backfill-scope", false, "按统一归类规则回填 scope")
	baseline := flag.String("baseline", "", "改动前的词库导出目录（配合 --classify）")
	configPath := flag.String("config", "config.yaml", "配置文件路径")
	write := flag.Bool("write", false, "允许写库（--accept / --classify / --backfill-scope 必须显式带上）")

	flag.Parse()

	if *fromSchema {
		if err := exportFromSchema(*schemaDir, *outDir); err != nil {
			fail(err)
		}
		return
	}

	if *accept || *classify || *verify || *backfill {
		if err := runDBCommand(dbOptions{
			ConfigPath: *configPath,
			Baseline:   *baseline,
			Accept:     *accept,
			Classify:   *classify,
			Verify:     *verify,
			Backfill:   *backfill,
			Write:      *write,
		}); err != nil {
			fail(err)
		}
		return
	}

	seed, err := lang.Load()
	if err != nil {
		fail(err)
	}
	if *stats {
		printStats(seed)
	}
	if *check {
		if err := checkSeed(seed); err != nil {
			fail(err)
		}
		fmt.Printf("词条种子校验通过：%d 个文件、%d 个模块、%d 条出厂词条\n",
			len(seed.Files), len(seed.Modules()), len(seed.Entries(lang.LangZhCN)))
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "✗", err)
	os.Exit(1)
}

func checkSeed(seed *lang.Seed) error {
	zhModules := map[string]struct{}{}
	for _, m := range moduleSetOf(seed, lang.LangZhCN) {
		zhModules[m] = struct{}{}
	}
	for _, m := range moduleSetOf(seed, lang.LangEnUS) {
		if _, ok := zhModules[m]; !ok {
			return fmt.Errorf("en-US 存在模块 %q，但 zh-CN 没有：基础语言必须覆盖全部模块", m)
		}
	}
	if len(zhModules) == 0 {
		return fmt.Errorf("zh-CN 没有任何词库文件")
	}
	return nil
}

func moduleSetOf(seed *lang.Seed, langCode string) []string {
	seen := map[string]struct{}{}
	for _, f := range seed.Files {
		if f.Lang == langCode {
			seen[f.Module] = struct{}{}
		}
	}
	out := make([]string, 0, len(seen))
	for m := range seen {
		out = append(out, m)
	}
	sort.Strings(out)
	return out
}

func printStats(seed *lang.Seed) {
	for _, langCode := range seed.Langs() {
		entries := seed.Entries(langCode)
		scopes := map[string]int{}
		for _, e := range entries {
			scopes[e.Scope]++
		}
		keys := make([]string, 0, len(scopes))
		for s := range scopes {
			keys = append(keys, s)
		}
		sort.Strings(keys)
		fmt.Printf("%s：%d 条 / %d 个模块", langCode, len(entries), len(moduleSetOf(seed, langCode)))
		for _, s := range keys {
			fmt.Printf(" / %s=%d", s, scopes[s])
		}
		fmt.Println()
	}
	fmt.Printf("摘要：%s\n", seed.DigestOf())
}
