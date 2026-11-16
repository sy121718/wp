package aicontract

import "go_wp/pkg/wiring"

// 本模块提供给装配期其他模块的能力键。
const CapAIService wiring.Key = "ai.AIService"

// CapIdempotencyStore 是写工具的幂等存储（值类型 pkg/mcp.IdempotencyStore）。
// 唯一实现依赖 ai 模块的表，因此由 ai 提供，别的模块不必 import ai/service。
const CapIdempotencyStore wiring.Key = "ai.IdempotencyStore"
