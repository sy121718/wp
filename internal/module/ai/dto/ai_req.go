package aidto

import (
	"fmt"
	"net/url"
)

// ProviderDeleteReq 是「删除供应商」这一个普通写 API 的请求体。
//
// 为什么要一个类型而不是直接读 id：写端点的字段契约由 DTO 生成（cmd/write-contracts
// 扫 binding.JSON[T] / Form[T] 的参数类型），只从 query/form 里读取 id 的端点在契约里没有权威
// 字段来源 —— 于是要么缺条目、要么逼生成器硬写一个 id。这里让 JSON 与字段契约共用
// 同一个类型源。
type ProviderDeleteReq struct {
	ID int64 `json:"id" form:"id" binding:"gt=0"`
}

// IDQuery 是 GET 端点读取 id 的查询参数。
//
// 原先是 c.Query("id") 加 binding.Field(c, "id") 的表单回退：共用它的三个 GET 端点
// （模型列表 / 会话详情 / 会话事件）路由上都不收表单体，回退永远读不到值 ——
// 多一个入口、多一个公共辅助函数，却没有任何一条请求能走到。
type IDQuery struct {
	ID int64 `form:"id" binding:"gt=0"`
}

// ModelLookupQuery 是按供应商与模型 ID 查询内置官方默认规格的参数。
type ModelLookupQuery struct {
	ProviderKey string `form:"providerKey" binding:"max=50"`
	ModelID     string `form:"modelId" binding:"max=120"`
}

type SaveProviderReq struct {
	ID          int64  `json:"id" form:"id"`
	ProviderKey string `json:"providerKey" form:"providerKey" binding:"max=50"`
	DisplayName string `json:"displayName" form:"displayName" binding:"max=100"`
	BaseURL     string `json:"baseUrl" form:"baseUrl" binding:"max=500"`
	Protocol    string `json:"protocol" form:"protocol" binding:"max=50"`
	APIKey      string `json:"apiKey" form:"apiKey"`
	Status      *int   `json:"status" form:"status"`
	Sort        int    `json:"sort" form:"sort"`
	Version     int64  `json:"version" form:"version"`

	UpdateBy int64 `json:"-"`
}

type SetStatusReq struct {
	ID       int64 `json:"id" form:"id"`
	Status   int   `json:"status" form:"status"`
	Version  int64 `json:"version" form:"version"`
	UpdateBy int64 `json:"-"`
}

// 显式提交 0 才表示停用，不能把漏传的状态当成停用。
func (r *SetStatusReq) ValidatePresence(values url.Values) error {
	if len(values["status"]) != 1 || (values.Get("status") != "0" && values.Get("status") != "1") {
		return fmt.Errorf("invalid status")
	}
	return nil
}

type SaveModelsReq struct {
	ProviderID int64 `json:"providerId" form:"providerId"`
	Version    int64 `json:"version" form:"version"`

	// 模型行由编辑器作为 JSON 数组提交。
	Models   []ModelEntry `json:"models" form:"-"`
	UpdateBy int64        `json:"-"`
}

// AppendModelsReq 是「把勾选的模型追加进目录」的请求。
//
// ModelIDs 是前端勾选出来的 id 原始列表（可重复、可带空白），去重与上限由 service 负责 ——
// controller 只绑定，不在绑定层做业务判断。
type AppendModelsReq struct {
	ProviderID int64    `json:"providerId" form:"providerId"`
	Version    int64    `json:"version" form:"version"`
	ModelIDs   []string `json:"modelIds" form:"modelIds"`
	UpdateBy   int64    `json:"-"`
}

type ProviderActionReq struct {
	ProviderID int64 `json:"providerId" form:"providerId"`
	Version    int64 `json:"version" form:"version"`
	UpdateBy   int64 `json:"-"`
}

type ChatReq struct {
	ExpertOnly      bool   `json:"-" form:"-"`
	ProviderKey     string `json:"provider_key" form:"provider_key" binding:"required,max=50"`
	Model           string `json:"model"        form:"model"        binding:"required,max=120"`
	Input           string `json:"input"        form:"input"        binding:"required,max=200000"`
	MaxOutputTokens int64  `json:"max_output_tokens" form:"max_output_tokens"`
	ReasoningEffort string `json:"reasoning_effort,omitempty" form:"reasoning_effort"`

	SessionID int64 `json:"session_id" form:"session_id"`
	UserID    int64 `json:"user_id"    form:"user_id"`

	Messages []ChatMessage `json:"-" form:"-"`

	Tools []ToolSpec `json:"-" form:"-"`
}
