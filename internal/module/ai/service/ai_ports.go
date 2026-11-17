package aiservice

import (
	"gorm.io/gorm"

	aimodel "go_wp/internal/module/ai/model"
)

// CallLogPort 是供应商调用流水的读 + 写端口。
//
// 同一张表只有一个 gorm 装配：启动层取一份、分别交给对话服务（写）与会话服务（读）。
type CallLogPort interface {
	CallLogWriter
	CallLogReader
}

// NewCallLogPort 构造调用流水端口（表归本模块）。
func NewCallLogPort(db *gorm.DB) CallLogPort { return aimodel.NewCallLogModel(db) }

// ToolCallLogPort 是工具调用流水的读 + 写端口（审计页读它、执行写它）。
type ToolCallLogPort interface {
	ToolCallLogWriter
	ToolCallLogReader
}

// NewToolCallLogPort 构造工具调用流水端口：写入器与审计读取共用同一个模型实例。
func NewToolCallLogPort(db *gorm.DB) ToolCallLogPort { return aimodel.NewToolCallLogModel(db) }
