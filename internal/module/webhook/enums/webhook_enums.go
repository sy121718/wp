package webhookenums

import (
	"net/http"

	"go_wp/pkg/facing"
)

const (
	EventTypeOrderPaid       = "order.paid"
	EventTypeOrderRefunded   = "order.refunded"
	EventTypeProductUpdated  = "product.updated"
	EventTypeContentPublishd = "content.published"
)

const (
	EndpointStatusDisabled = 0
	EndpointStatusEnabled  = 1
)

const (
	DeliveryStatusPending    = "pending"
	DeliveryStatusDelivering = "delivering"
	DeliveryStatusDelivered  = "delivered"
	DeliveryStatusFailed     = "failed"
)

const (
	MsgSaveSuccess   = "MsgWhSaveOk"
	MsgDeleteSuccess = "MsgWhDeleteOk"
	MsgStatusSuccess = "MsgWhStSuccess"
	MsgRetryQueued   = "MsgWhRetryQueue"

	ErrInvalidParam      = "ErrWhBadParam"
	ErrEndpointNotFound  = "ErrWhNoEndpoint"
	ErrEventTypeRequired = "ErrWhNeedEvtTyp"
	ErrTargetURLRequired = "ErrWhTgtUrlNeed"
	ErrSecretRequired    = "ErrWhSecretNeed"

	ErrURLMalformed         = "ErrWhUrlBad"
	ErrURLSchemeUnsupported = "ErrWhURLScheme"
	ErrURLHostMissing       = "ErrWhNoURLHost"
	ErrURLUnresolvable      = "ErrWhUrlNoDNS"
	ErrURLDenied            = "ErrWhUrlDenied"

	ErrDeliveryNotFound   = "ErrWhDlvMissing"
	ErrDeliveryNotFailed  = "ErrWhDlvNotFail"
	ErrDeliveryNotPending = "ErrWhDlvNotPend"
)

func Err(key string) error {
	status := http.StatusBadRequest
	switch key {
	case ErrEndpointNotFound, ErrDeliveryNotFound:
		status = http.StatusNotFound
	case ErrDeliveryNotFailed, ErrDeliveryNotPending:
		status = http.StatusConflict
	}
	return facing.WithStatus(facing.New(key), status)
}
