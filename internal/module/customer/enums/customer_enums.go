package customerenums

import (
	"net/http"

	"go_wp/pkg/facing"
)

const (
	ErrCustomerInvalidID                = "custFormBadId"
	KeyCustomerCohortUnavailable        = "custCohUnavail"
	KeyCustomerCapabilityMissing        = "custListNoCap"
	KeyCustomerFilterRfmUnavailable     = "custFiltRfmNA"
	KeyCustomerFilterSegmentUnavailable = "custFiltSegNA"
	KeyCustomerFilterActUnavailable     = "custFiltActNA"
	KeyCustomerFilterTierTruncated      = "custFiltTierCut"
	KeyCustomerFilterTierUnavailable    = "custFiltTierNA"
	KeyCustomerRfmUnavailable           = "custRfmUnavail"
	KeyCustomerProjectInvalid           = "custProjBad"
)

func Err(key string) error {
	status := http.StatusBadRequest
	switch key {
	case KeyCustomerCapabilityMissing, KeyCustomerCohortUnavailable, KeyCustomerRfmUnavailable,
		KeyCustomerFilterActUnavailable, KeyCustomerFilterSegmentUnavailable,
		KeyCustomerFilterRfmUnavailable, KeyCustomerFilterTierUnavailable:
		status = http.StatusServiceUnavailable
	case KeyCustomerFilterTierTruncated:
		status = http.StatusUnprocessableEntity
	case KeyCustomerProjectInvalid:
		status = http.StatusForbidden
	}
	return facing.WithStatus(facing.New(key), status)
}
