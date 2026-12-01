package builder

import (
	"errors"
	"fmt"
)

var ErrPageDocumentEmpty = errors.New("页面文档为空")

type PageSettingsError struct {
	Err error
}

func (e *PageSettingsError) Error() string {
	if e == nil || e.Err == nil {
		return "页面设置: "
	}
	return "页面设置: " + e.Err.Error()
}

func (e *PageSettingsError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

type NodeDepthError struct {
	Index int
	Depth int
	Max   int
}

func (e *NodeDepthError) Error() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("顶级节点 %d: 组件树深度 %d 超过上限 %d（嵌套失控，请简化结构）", e.Index, e.Depth, e.Max)
}

type NodeInvalidError struct {
	Index int
	// NodeID / Field / Expected 是保存失败时可跳转的定位事实：
	// 服务端只给出「哪个节点的哪个字段、期望什么格式」，不泄漏内部原文。
	NodeID   string
	Field    string
	Expected string
	Err      error
}

func (e *NodeInvalidError) Error() string {
	if e == nil {
		return ""
	}
	// 定位事实只取服务端已知的安全字段，不拼入组件内部原文（避免泄漏实现细节）。
	if e.NodeID != "" {
		location := "节点 " + e.NodeID
		if e.Field != "" {
			location += " 字段 " + e.Field
		}
		if e.Expected != "" {
			location += " 期望 " + e.Expected
		}
		return location + ": " + e.Err.Error()
	}
	return fmt.Sprintf("顶级节点 %d: %v", e.Index, e.Err)
}

// Location 返回可直接展示给编辑器用户的定位信息。字段缺失时返回空串，
// 调用方据此决定是否展示定位段；文案只含节点 id、字段名与期望格式。
func (e *NodeInvalidError) Location() (nodeID, field, expected string) {
	if e == nil {
		return "", "", ""
	}
	return e.NodeID, e.Field, e.Expected
}

func (e *NodeInvalidError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}
