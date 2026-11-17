package aidto

import json "go_wp/pkg/jsonx"

// RPCRequest 是外部 MCP 端点接收的 JSON-RPC 报文。
type RPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

// ToolCallParamsReq 是 tools/call 的 params：工具名与调用参数。
type ToolCallParamsReq struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}
