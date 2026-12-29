package blockenums

import (
	"net/http"

	"go_wp/pkg/facing"
	"go_wp/pkg/response"
)

const (
	MsgBlockTitle = "MsgBlockTitle"

	ErrBlockParamRequired = "ErrBlkNeedParam"
	ErrBlockNotFound      = "ErrBlockMissing"
	ErrProjectNotFound    = "ErrProjMissing"

	ErrBlockProjectRequired   = "ErrBlockPrjNeed"
	ErrBlockNameRequired      = "ErrBlockNameReq"
	ErrBlockInvalidDoc        = "ErrBlockBadDoc"
	ErrBlockInvalidKind       = "ErrBlockBadKind"
	ErrBlockInvalidCategory   = "ErrBlockBadCat"
	ErrBlockDuplicate         = "ErrBlockDup"
	ErrBlockPresetInvalid     = "ErrBadBlkPreset"
	ErrBlockPresetUnavailable = "ErrBlkPresetNA"

	ErrBlockRefresh         = "ErrBlkRefresh"
	ErrBlockVersionConflict = "ErrBlkVerClash"

	ErrBlockInvalidReuseMode = "ErrBlkReuseBad"
	ErrBlockInUse            = "ErrBlockInUse"

	MsgBlockCloned = "MsgBlockCloned"

	MsgBlockUsagePageDocument         = "MsgUsePageDoc"
	MsgBlockUsagePageStructure        = "MsgUsePageShell"
	MsgBlockUsagePageRevision         = "MsgUsePageRev"
	MsgBlockUsageThemeSlot            = "MsgUseThemeSlot"
	MsgBlockUsageBlockDocument        = "MsgUseBlockDoc"
	MsgBlockUsageContentTemplate      = "MsgUseCntTpl"
	MsgBlockUsagePresentationInstance = "MsgUsePresInst"
	MsgBlockUsageArticleBody          = "MsgUseArtBody"
	MsgBlockUsageProductDescription   = "MsgUseProdDesc"

	MsgInternalError = response.InternalKey

	ImpactUnavailableNoPageCapability  = "blkImpactNoPg"
	ImpactUnavailableProjectReadFailed = "blkImpactProjNA"
	RefCountUnknown                    = "blkRefCountUnk"
	RefCountNone                       = "blkRefCountNone"
	RefCountPages                      = "blkRefCountPgs"
	UsageMore                          = "blkUsageMore"
	ContentSavedRebuildQueued          = "blkSavedRepub"

	ImpactStagePlan  = "pgImpactPlan"
	ImpactStageBuild = "pgImpactBuild"
)

func Err(key string) error {
	err := facing.New(key)
	switch key {
	case ErrBlockRefresh:
		return facing.WithStatus(err, http.StatusInternalServerError)
	case ErrBlockNotFound, ErrProjectNotFound:
		return facing.WithStatus(err, http.StatusNotFound)
	case ErrBlockDuplicate, ErrBlockInUse, ErrBlockVersionConflict:
		return facing.WithStatus(err, http.StatusConflict)
	case ErrBlockProjectRequired, ErrBlockNameRequired, ErrBlockInvalidDoc, ErrBlockInvalidKind, ErrBlockInvalidCategory, ErrBlockInvalidReuseMode,
		ErrBlockParamRequired, ErrBlockPresetInvalid, ErrBlockPresetUnavailable:
		return facing.WithStatus(err, http.StatusBadRequest)
	}
	return err
}

// 区块复用模式：全局复用（可被页面引用）与模板复用。
const (
	ReuseGlobal   = "global"
	ReuseTemplate = "template"
)
