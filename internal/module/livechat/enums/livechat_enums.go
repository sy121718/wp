package livechatenums

// 会话状态常量。
const (
	StatusBotAuto      = "bot_auto"
	StatusPendingAgent = "pending_agent"
	StatusHumanHandoff = "human_handoff"
	StatusClosed       = "closed"
)

// 坐席在线状态常量。
const (
	PresenceOnline  = "online"
	PresenceBusy    = "busy"
	PresenceOffline = "offline"
)

// 消息发送方常量。
const (
	SenderVisitor = "visitor"
	SenderAI      = "ai"
	SenderAdmin   = "admin"
	SenderSystem  = "system"
)

// 悬浮球位置常量。
const (
	PositionBottomRight = "bottom-right"
	PositionBottomLeft  = "bottom-left"
)
