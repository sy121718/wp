package pubenums

import "strings"

// ReceiptAttemptVerdict 是一次发布回执写入尝试的判定结果。
type ReceiptAttemptVerdict int

const (
	ReceiptAttemptNoEvidence ReceiptAttemptVerdict = iota

	ReceiptAttemptInProgress

	ReceiptAttemptSucceeded

	ReceiptAttemptFailed
)

const (
	ReceiptActionSwitchActive = "switch_active"

	ReceiptActionUpdateURL = "update_url"

	ReceiptActionRollback = "rollback"

	ReceiptActionDeactivate = "deactivate"

	ReceiptActionWithdrawTarget = "withdraw_target"

	ReceiptActionRetireLocales = "retire_locales"
)

const (
	ReceiptSourcePage = "page"

	ReceiptSourcePresentation = "presentation"

	ReceiptSourceProject = "project"
)

// ReceiptOwner 标识一条发布回执的归属来源。
type ReceiptOwner struct {
	SourceType string `json:"sourceType"`

	SourceID string `json:"sourceId"`
}

// IsZero 判断归属来源与标识是否未填写。
func (o ReceiptOwner) IsZero() bool {
	return o.SourceType == "" || o.SourceID == ""
}

// IsProject 判断归属是否为工程级来源。
func (o ReceiptOwner) IsProject() bool {
	return strings.TrimSpace(o.SourceType) == ReceiptSourceProject
}

// ReceiptPathIdentity 记录一条访问路径对应的产物与回执身份。
type ReceiptPathIdentity struct {
	ArtifactID string `json:"artifactId,omitempty"`

	ReceiptID string `json:"receiptId,omitempty"`

	Locator string `json:"locator,omitempty"`
}
