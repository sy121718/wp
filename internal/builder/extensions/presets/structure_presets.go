package presets

import (
	"context"
	_ "embed"
	"fmt"
	"slices"
	"sync"

	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
)

//go:embed structure-library/catalog.json
var structureLibraryJSON []byte

type structurePresetEntry struct {
	Key      string          `json:"key"`
	Version  int             `json:"version"`
	Role     string          `json:"role"`
	Label    string          `json:"label"`
	Group    string          `json:"group"`
	Sources  []string        `json:"sources"`
	Document json.RawMessage `json:"document"`
	Assets   []string        `json:"assets"`
}

// StructurePresetOption 仅提供目录事实，权威文档由服务端按键与版本解析。
type StructurePresetOption struct {
	Key     string
	Version int
	Role    string
	Label   string
	Group   string
	Sources []string
}

var readStructureLibrary = sync.OnceValues(func() ([]structurePresetEntry, error) {
	var library struct {
		SchemaVersion int                    `json:"schemaVersion"`
		Presets       []structurePresetEntry `json:"presets"`
	}
	if err := json.Unmarshal(structureLibraryJSON, &library); err != nil {
		return nil, fmt.Errorf("结构预设目录不可读: %w", err)
	}
	if library.SchemaVersion != 1 {
		return nil, ErrPresetUnavailable
	}
	seen := make(map[string]bool, len(library.Presets))
	for _, entry := range library.Presets {
		if entry.Key == "" || entry.Version < 1 || seen[entry.Key] ||
			(entry.Role != "header" && entry.Role != "footer") || len(entry.Document) == 0 {
			return nil, ErrPresetUnavailable
		}
		seen[entry.Key] = true
	}
	return library.Presets, nil
})

// StructurePresetOptions 返回独立页眉页脚预设，不混入整站、商品与文章预设。
func StructurePresetOptions() ([]StructurePresetOption, error) {
	entries, err := readStructureLibrary()
	if err != nil {
		return nil, err
	}
	out := make([]StructurePresetOption, 0, len(entries))
	for _, entry := range entries {
		out = append(out, StructurePresetOption{Key: entry.Key, Version: entry.Version, Role: entry.Role,
			Label: entry.Label, Group: entry.Group, Sources: slices.Clone(entry.Sources)})
	}
	return out, nil
}

// ResolveStructurePreset 严格校验角色与版本；创建后仍使用目标工程的模板与媒体访问边界。
func ResolveStructurePreset(ctx context.Context, key string, version int, role string) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if role != "header" && role != "footer" {
		return nil, ErrPresetUnavailable
	}
	entries, err := readStructureLibrary()
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.Key != key || entry.Version != version || entry.Role != role {
			continue
		}
		doc, err := builder.ParsePage(entry.Document)
		if err != nil {
			return nil, err
		}
		if err := builder.ValidatePage(doc); err != nil {
			return nil, err
		}
		return slices.Clone(entry.Document), nil
	}
	return nil, ErrPresetUnavailable
}
