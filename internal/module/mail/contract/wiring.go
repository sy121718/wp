package mailcontract

import "go_wp/pkg/wiring"

// 本模块提供给装配期其他模块的能力键。
const CapMailService wiring.Key = "mail.MailService"
const CapTrackingService wiring.Key = "mail.TrackingService"
