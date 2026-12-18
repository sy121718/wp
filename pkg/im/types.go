package im

import "go_wp/pkg/im/provider"

type (
	Platform         = provider.Platform
	TargetType       = provider.TargetType
	ConnState        = provider.ConnState
	EventKind        = provider.EventKind
	Capabilities      = provider.Capabilities
	ExternalUser      = provider.ExternalUser
	CapabilityItem    = provider.CapabilityItem
	CapabilityReport  = provider.CapabilityReport
	RoomManager       = provider.RoomManager
	PlatformInspector = provider.PlatformInspector
	DriverConfig      = provider.DriverConfig
	InboundEvent     = provider.InboundEvent
	OutboundMessage  = provider.OutboundMessage
	CardActionButton = provider.CardActionButton
	CardMessage      = provider.CardMessage
	SendResult       = provider.SendResult
	StatusSnapshot   = provider.StatusSnapshot
	EventHandler     = provider.EventHandler
	Driver           = provider.Driver
)

const (
	PlatformFeishu   = provider.PlatformFeishu
	PlatformLark     = provider.PlatformLark
	PlatformDingTalk = provider.PlatformDingTalk
	PlatformWeComBot = provider.PlatformWeComBot
)

const (
	TargetUser = provider.TargetUser
	TargetChat = provider.TargetChat
)

const (
	StateDisconnected = provider.StateDisconnected
	StateConnecting   = provider.StateConnecting
	StateConnected    = provider.StateConnected
	StateError        = provider.StateError
)

const (
	EventMessage    = provider.EventMessage
	EventCardAction = provider.EventCardAction
	EventEnterChat  = provider.EventEnterChat
)
