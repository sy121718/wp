package result

// LCPElement 仅传递可定位的节点、渲染框及唯一匹配到的图片传输信息。
type LCPElement struct {
	NodeID        string `json:"nodeId,omitempty"`
	Resource      string `json:"resource,omitempty"`
	Width         int    `json:"width,omitempty"`
	Height        int    `json:"height,omitempty"`
	TransferBytes int    `json:"transferBytes,omitempty"`
}
