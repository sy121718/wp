package imbotenums

const (
	PlatformFeishu   = "feishu"
	PlatformLark     = "lark"
	PlatformDingTalk = "dingtalk"
	PlatformWeComBot = "wecombot"
)

const (
	TargetUser = "user"
	TargetChat = "chat"
)

const (
	StatusDisabled = 0
	StatusEnabled  = 1
)

const (
	BizTypeTest   = "test"
	BizTypeReport = "report"
	BizTypeAlert  = "alert"
)

const (
	DeliveryStatusOK     = "ok"
	DeliveryStatusFailed = "failed"
)

const (
	MetricTraffic   = "traffic"
	MetricOrders    = "orders"
	MetricInventory = "inventory"
)

func ValidPlatform(p string) bool {
	return p == PlatformFeishu || p == PlatformLark || p == PlatformDingTalk || p == PlatformWeComBot
}

func ValidTargetType(t string) bool {
	return t == TargetUser || t == TargetChat
}
