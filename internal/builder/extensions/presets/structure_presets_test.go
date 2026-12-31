package presets

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go_wp/pkg/builder"
)

type emptyPresetCollections struct{}

func (emptyPresetCollections) ResolveCollection(context.Context, string, map[string]string) ([]map[string]any, error) {
	return nil, nil
}

func TestStructurePresetsPortableAndCompilable(t *testing.T) {
	entries, err := readStructureLibrary()
	if err != nil || len(entries) == 0 {
		t.Fatalf("目录缺失: %v", err)
	}
	set := presetComponentSet(t)
	seen := map[string]bool{}
	for _, e := range entries {
		t.Run(e.Key, func(t *testing.T) {
			if seen[e.Key] || e.Version < 1 || len(e.Sources) == 0 || e.Group == "" {
				t.Fatal("目录身份或来源不合法")
			}
			seen[e.Key] = true
			raw, err := ResolveStructurePreset(t.Context(), e.Key, e.Version, e.Role)
			if err != nil {
				t.Fatal(err)
			}
			for _, forbidden := range []string{"/storage/", "/wd-", "https://woodmart.", `"fontFamily"`, `"themeOverride"`, `"panelBlockId"`} {
				if bytes.Contains(raw, []byte(forbidden)) {
					t.Fatalf("存在不可移植依赖 %s", forbidden)
				}
			}
			page, err := builder.ParsePage(raw)
			if err != nil {
				t.Fatal(err)
			}
			compiled, err := builder.Compile(page, builder.WithComponentSet(set), builder.WithCollectionResolver(emptyPresetCollections{}), builder.WithProjectID("00000000-0000-4000-8000-000000000099"), builder.WithLanguage("zh-CN"))
			if err != nil || compiled == nil || strings.TrimSpace(compiled.HTML) == "" {
				t.Fatalf("预设编译失败: %v", err)
			}
			for _, url := range e.Assets {
				if !strings.HasPrefix(url, "/static/presets/wd/") {
					t.Fatalf("非法资产 %s", url)
				}
				data, err := os.ReadFile(filepath.Join("../../../templates/static", strings.TrimPrefix(url, "/static/")))
				if err != nil {
					t.Fatal(err)
				}
				sum := sha256.Sum256(data)
				if strings.TrimSuffix(filepath.Base(url), filepath.Ext(url)) != hex.EncodeToString(sum[:]) {
					t.Fatalf("资产摘要错误: %s", url)
				}
			}
			raw[0] = '!'
			again, err := ResolveStructurePreset(t.Context(), e.Key, e.Version, e.Role)
			if err != nil || again[0] == '!' {
				t.Fatal("共享文档被调用者污染")
			}
			other := "header"
			if e.Role == "header" {
				other = "footer"
			}
			if _, err := ResolveStructurePreset(t.Context(), e.Key, e.Version, other); err == nil {
				t.Fatal("跨角色使用未拒绝")
			}
		})
	}
	options, err := StructurePresetOptions()
	if err != nil {
		t.Fatal(err)
	}
	options[0].Sources[0] = "tampered"
	again, err := StructurePresetOptions()
	if err != nil {
		t.Fatal(err)
	}
	if again[0].Sources[0] == "tampered" {
		t.Fatal("来源切片未隔离")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := ResolveStructurePreset(ctx, entries[0].Key, entries[0].Version, entries[0].Role); err == nil {
		t.Fatal("取消请求未拒绝")
	}
	if _, err := ResolveStructurePreset(t.Context(), "unknown", 1, "header"); err == nil {
		t.Fatal("未知预设回退")
	}
}
