package jet

import "strings"

// enumTone 把枚举种类与原始取值映射成展示档位。
//
// 它住在这里而不是业务 enums：配色是视图的决定，换主题或换档位不该改业务层。
// enum_badge.html 片段与需要拼 class 的筛选标签共用这一份映射。
func enumTone(kind, value any) string {
	k := strings.TrimSpace(stringify(kind))
	v := strings.TrimSpace(stringify(value))
	switch k {
	case "orderStatus":
		switch v {
		case "pending":
			return "warn"
		case "paid", "ready_to_ship", "partial_shipped", "shipped", "reshipping", "returned":
			return "info"
		case "completed":
			return "ok"
		case "refunded", "failed":
			return "danger"
		}
	case "returnStatus":
		switch v {
		case "requested", "approved", "received":
			return "warn"
		case "completed":
			return "ok"
		}
	case "couponState":
		switch v {
		case "enabled":
			return "ok"
		case "expired", "exhausted":
			return "danger"
		case "not_started":
			return "warn"
		}
	}
	return "mute"
}
