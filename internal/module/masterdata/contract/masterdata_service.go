package masterdatacontract

import (
	"bytes"
	"context"
	"strconv"
	"strings"

	"gorm.io/gorm"

	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils/money"
)

type FieldSnapshot map[string]string

type ChangeInput struct {
	ProjectID string

	EntityType string

	EntityID string

	EntityLabel string

	Action string

	Origin string

	OperatorID string
	Before     FieldSnapshot
	After      FieldSnapshot
}

type MasterDataService interface {
	RecordChangesTx(ctx context.Context, tx *gorm.DB, inputs []*ChangeInput) (err error)
}

func FormatPrice(v float64) string {
	return money.FormatAudit(v)
}

func FormatPricePtr(v *float64) string {
	if v == nil {
		return ""
	}
	return FormatPrice(*v)
}

func FormatBool(v bool) string {
	return strconv.FormatBool(v)
}

func FormatInt(v int) string {
	return strconv.Itoa(v)
}

func FormatStringPtr(v *string) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(*v)
}

func FormatJSON(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		return string(raw)
	}
	return buf.String()
}

func NewSnapshot(pairs ...string) FieldSnapshot {
	out := FieldSnapshot{}
	for i := 0; i+1 < len(pairs); i += 2 {
		out[pairs[i]] = pairs[i+1]
	}
	return out
}
