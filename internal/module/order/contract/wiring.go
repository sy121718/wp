package ordercontract

import "go_wp/pkg/wiring"

// 本模块提供给装配期其他模块的能力键。
const CapCurrencyService wiring.Key = "order.CurrencyService"
const CapShipmentService wiring.Key = "order.ShipmentService"
const CapOrderService wiring.Key = "order.OrderService"
const CapReturnService wiring.Key = "order.ReturnService"
const CapCouponService wiring.Key = "order.CouponService"
