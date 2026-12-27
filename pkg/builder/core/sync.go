package core

import (
	"fmt"
	"regexp"
	"strings"

	json "go_wp/pkg/jsonx"
)

const (
	SyncRoleBoth   = ""
	SyncRoleSource = "source"
	SyncRoleTarget = "target"
)

// SyncCapableTypes 列举当前真正实现了索引联动（sky:sync-change / sky:sync-set）的组件类型。
// 检查器仅对这些组件显示联动组与联动角色，避免给不支持的组件暴露无效配置。
var SyncCapableTypes = map[string]bool{
	"core.tabs":          true,
	"core.cardstack":     true,
	"core.deckstage":     true,
	"core.imagecarousel": true,
	"core.slider":        true,
	"core.arcgallery":    true,
	"core.acrylicorbit":  true,
	"core.genevapager":   true,
	"core.accordion":     true,
	"core.stepper":       true,
	"core.pricingtoggle": true,
	"core.filterchips":   true,
}

// SupportsSync 报告指定组件类型是否真正支持多组件索引联动组。
func SupportsSync(componentType string) bool {
	return SyncCapableTypes[strings.TrimSpace(componentType)]
}

var syncGroupRe = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,40}$`)

// SyncConfig 描述节点的声明式索引联动组配置。
type SyncConfig struct {
	Group string `json:"syncGroup,omitempty"`
	Role  string `json:"syncRole,omitempty"`
}

// ValidateSyncConfig 校验联动组名称与角色枚举。
func ValidateSyncConfig(cfg SyncConfig, nodeID string) error {
	group := strings.TrimSpace(cfg.Group)
	if group != "" && !syncGroupRe.MatchString(group) {
		return fmt.Errorf("节点 %s: 联动组名只允许字母、数字、下划线或连字符（1~40 字符）: %q", nodeID, cfg.Group)
	}
	switch cfg.Role {
	case SyncRoleBoth, SyncRoleSource, SyncRoleTarget:
	default:
		return fmt.Errorf("节点 %s: 无效的联动角色: %q", nodeID, cfg.Role)
	}
	return nil
}

// NodeSyncConfig 从节点属性中读取 advanced.syncGroup / advanced.syncRole。
func NodeSyncConfig(node *Node) (SyncConfig, error) {
	if node == nil || len(node.Props) == 0 {
		return SyncConfig{}, nil
	}
	var holder struct {
		Advanced struct {
			SyncGroup string `json:"syncGroup"`
			SyncRole  string `json:"syncRole"`
		} `json:"advanced"`
	}
	if err := json.Unmarshal(node.Props, &holder); err != nil {
		return SyncConfig{}, nil
	}
	cfg := SyncConfig{
		Group: strings.TrimSpace(holder.Advanced.SyncGroup),
		Role:  strings.TrimSpace(holder.Advanced.SyncRole),
	}
	if err := ValidateSyncConfig(cfg, node.ID); err != nil {
		return SyncConfig{}, err
	}
	return cfg, nil
}
