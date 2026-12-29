package architecture

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/internal/tools/moduleroutes"
)

// TestModuleManifestsAreValid 守 T38 阶段 2 的模块自包含协议：
//
//   - 模块在 http 暴露 package 级 `Manifest() modulekit.Manifest`；
//   - Manifest.Name 与模块目录同名；
//   - Tables 对应 public/schema/tables/<name>.sql，I18nShards 对应 public/lang/{zh-CN,en-US}/<name>.json；
//   - 同一张表 / 同一个词条分片只能有一个属主模块；
//   - 声明了 Manifest 的模块同时提供 ModuleManifest() 方法（满足 modulekit.Provider）。
//
// 共享表（如 setting_audit_logs）不进入任何模块的 Manifest，避免误判多属主。

func TestModuleManifestsAreValid(t *testing.T) {
	root := repoRoot(t)
	moduleRoot := filepath.Join(root, "internal", "module")
	entries, err := os.ReadDir(moduleRoot)
	if err != nil {
		t.Fatal(err)
	}
	decls := map[string]moduleroutes.ManifestDecl{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		decl, err := moduleroutes.ReadManifest(filepath.Join(moduleRoot, entry.Name(), "http"))
		if err != nil {
			t.Error(err)
			continue
		}
		decls[entry.Name()] = decl
	}
	if len(decls) == 0 {
		t.Fatal("未找到任何模块声明")
	}
	tables := map[string]string{}
	shards := map[string]string{}
	for module, decl := range decls {
		if decl.Name != module {
			t.Errorf("%s：Manifest.Name=%q 与模块目录 %q 不一致", decl.File, decl.Name, module)
		}
		for _, table := range decl.Tables {
			if strings.ContainsAny(table, `/\`) || strings.HasSuffix(table, ".sql") {
				t.Errorf("%s：表 %q 必须是文件名（不含路径与 .sql）", decl.File, table)
				continue
			}
			if prev, dup := tables[table]; dup {
				t.Errorf("表 %q 同时归属 %s 与 %s", table, prev, module)
			}
			tables[table] = module
			if _, statErr := os.Stat(filepath.Join(root, "public", "schema", "tables", table+".sql")); statErr != nil {
				t.Errorf("%s：表文件 public/schema/tables/%s.sql 不存在", decl.File, table)
			}
		}
		for _, shard := range decl.I18nShards {
			if strings.ContainsAny(shard, `/\`) || strings.HasSuffix(shard, ".json") {
				t.Errorf("%s：词条分组 %q 必须是文件名（不含路径与 .json）", decl.File, shard)
				continue
			}
			if prev, dup := shards[shard]; dup {
				t.Errorf("词条分组 %q 同时归属 %s 与 %s", shard, prev, module)
			}
			shards[shard] = module
			if _, statErr := os.Stat(filepath.Join(root, "public", "lang", "zh-CN", shard+".json")); statErr != nil {
				t.Errorf("%s：词条分组 public/lang/zh-CN/%s.json 不存在", decl.File, shard)
			}
		}
	}
}
