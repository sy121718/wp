package l10ndto

import (
	"strings"

	l10nenums "go_wp/internal/module/l10n/enums"
)

// AIProgressReq 只承载工程号：工程隔离由 ResolveProjectID 的 Exists 校验与
// 下游 rls.InProjectScopeTx 承担，与后台其它页面同一口径。
type AIProgressReq struct {
	ProjectID string `form:"projectId"`
}

// ListReq 是翻译中心列表查询（只读查询串）。
// ProjectID 允许为空：列表页缺省时自动选中首个工程；编辑/导出端点在各自控制器校验必填。
type ListReq struct {
	ProjectID  string   `form:"projectId"`
	EntityType string   `form:"type"`
	Lang       string   `form:"lang"`
	Keyword    string   `form:"q"`
	Sync       string   `form:"-"`
	Syncs      []string `form:"sync"`
	Draft      string   `form:"draft"`
	// Format 只用于导出（csv 或 json）；EntityID 定位单个实体。
	Format   string `form:"format"`
	EntityID string `form:"entityId"`
	Page     int    `form:"page"`
	Limit    int    `form:"limit"`
}

// SlotReq 是单个槽位的写请求（草稿 / 审核 / 清空 / 套用记忆共用）。
type SlotReq struct {
	ProjectID  string `form:"projectId" binding:"required"`
	EntityType string `form:"entityType" binding:"required"`
	EntityID   string `form:"entityId" binding:"required"`
	SlotPath   string `form:"slotPath" binding:"required"`
	Lang       string `form:"lang" binding:"required"`
	Text       string `form:"text"`
	// Action 是卡片上的附加动作：clear 回退主语言、tm 套用翻译记忆、approve 保存并生效；空值即存草稿。
	Action string `form:"action"`
	// Mode=draft 存草稿；Mode=approve 存草稿并立即审核生效。
	Mode               string `form:"mode"`
	ExpectedVersion    int64  `form:"expectedVersion"`
	ExpectedSourceHash string `form:"expectedSourceHash"`
}

// RolePreviewReq 只接收已保存的字段标识，原文与角色提示由服务端读取。
type RolePreviewReq struct {
	ProjectID  string `form:"projectId" binding:"required,uuid"`
	EntityType string `form:"entityType" binding:"required,max=64"`
	EntityID   string `form:"entityId" binding:"required,max=128"`
	SlotPath   string `form:"slotPath" binding:"required,max=1024"`
	Lang       string `form:"lang" binding:"required,max=35"`
	Role       string `form:"role" binding:"required,max=64"`
}

// ImportReq 是导入请求：格式由 format 决定，内容为文本。
type ImportReq struct {
	ProjectID  string `form:"projectId" binding:"required"`
	EntityType string `form:"entityType" binding:"required"`
	EntityID   string `form:"entityId" binding:"required"`
	Lang       string `form:"lang" binding:"required"`
	Format     string `form:"format"`
	Payload    string `form:"payload" binding:"required"`
}

// BatchSaveReq 是一整屏槽位的批量保存请求：三组字段按槽位对齐。
type BatchSaveReq struct {
	ProjectID        string   `form:"projectId" binding:"required"`
	EntityType       string   `form:"entityType" binding:"required"`
	EntityID         string   `form:"entityId" binding:"required"`
	Lang             string   `form:"lang" binding:"required"`
	Mode             string   `form:"mode"`
	Paths            []string `form:"paths"`
	Texts            []string `form:"texts"`
	ExpectedVersions []int64  `form:"expectedVersions"`
}

// TextAt 交第 i 个槽位的译文；缺项按空串处理。
func (r BatchSaveReq) TextAt(i int) string {
	if i < 0 || i >= len(r.Texts) {
		return ""
	}
	return r.Texts[i]
}

// VersionAt 交第 i 个槽位的期望版本；缺项按 0（新槽位）处理。
func (r BatchSaveReq) VersionAt(i int) int64 {
	if i < 0 || i >= len(r.ExpectedVersions) {
		return 0
	}
	return r.ExpectedVersions[i]
}

// Normalize 去空白并把缺省的 mode 收窄成 draft。
func (r *BatchSaveReq) Normalize() {
	r.ProjectID = strings.TrimSpace(r.ProjectID)
	r.EntityType = strings.TrimSpace(r.EntityType)
	r.EntityID = strings.TrimSpace(r.EntityID)
	r.Lang = strings.TrimSpace(r.Lang)
	r.Mode = strings.TrimSpace(r.Mode)
	if r.Mode == "" {
		r.Mode = "draft"
	}
}

// AIReq 是 AI 预译动作请求：action=enqueue 派发（有 slotPath 即单条）、approve 批量审核、cancel 取消。
type AIReq struct {
	ProjectID  string   `form:"projectId" binding:"required"`
	EntityType string   `form:"entityType" binding:"required"`
	EntityID   string   `form:"entityId"`
	SlotPath   string   `form:"slotPath"`
	Lang       string   `form:"lang"`
	Keyword    string   `form:"q"`
	Sync       string   `form:"-"`
	Syncs      []string `form:"sync"`
	Draft      string   `form:"draft"`
	Mode       string   `form:"mode"`
	Action     string   `form:"action"`
}

// Validate 明确区分单条、整篇、全部目标语言与按列表筛选，禁止因缺少实体或语言而扩大范围。
func (r *AIReq) Validate() error {
	entity, slot, lang := r.EntityID != "", r.SlotPath != "", r.Lang != ""
	for _, value := range []string{r.ProjectID, r.EntityType, r.EntityID, r.SlotPath, r.Lang} {
		if strings.TrimSpace(value) != value {
			return l10nenums.Err(l10nenums.ErrInvalidParam)
		}
	}
	switch r.Action {
	case "cancel":
		if entity && !slot && !lang && r.Mode == "" {
			return nil
		}
	case "approve":
		if r.Mode == "batch" && !entity && !slot && lang {
			return nil
		}
	case "enqueue":
		switch r.Mode {
		case "batch":
			if !entity && !slot && lang {
				return nil
			}
		case "manual":
			if entity && slot && lang {
				return nil
			}
		case "entity":
			if entity && !slot && lang {
				return nil
			}
		case "all":
			if entity && !slot && !lang {
				return nil
			}
		}
	}
	return l10nenums.Err(l10nenums.ErrInvalidParam)
}

// SettingsReq 是工程级 AI 预译设置保存。
type SettingsReq struct {
	ProjectID       string `form:"projectId" binding:"required"`
	AutoTranslate   int    `form:"autoTranslate"`
	ProviderKey     string `form:"providerKey"`
	Model           string `form:"model"`
	MaxConcurrency  int    `form:"maxConcurrency"`
	BatchLimit      int    `form:"batchLimit"`
	ExpectedVersion int64  `form:"expectedVersion"`
}
