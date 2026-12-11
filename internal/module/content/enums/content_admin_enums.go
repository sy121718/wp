package contentenums

const (
	OkCreated = "artOkCreated"
	OkSaved   = "artOkSaved"
	OkDeleted = "artOkDeleted"

	ErrMissingID    = "ErrMissingID"
	ErrMissingTitle = "ErrMissingTitle"
	ErrMissingSlug  = "ErrMissingSlug"

	// ListHeading 是文章列表标题（admin/articles.html），也作为评论实体类型的展示标签。
	ListHeading = "artsHeading"

	PreviewNeedSave    = "artPrevNeedSave"
	PreviewUnavailable = "artPreviewNA"
	PreviewFailed      = "artPreviewFail"
	PreviewEmpty       = "artPreviewEmpty"

	ImportErrEmptyBody        = "ErrEmptyBody"
	ImportErrNoProject        = "ErrNoProject"
	ImportErrNoPath           = "ErrNoPath"
	ImportErrNoPageCapability = "ErrArtImpNoPg"
	ImportErrDepsMissing      = "ErrDepsMissing"

	ImportResultCount = "artImpResultNum"

	ImportNodeHeading   = "artNodeHeading"
	ImportNodeText      = "artNodeText"
	ImportNodeList      = "artNodeList"
	ImportNodeQuote     = "artNodeQuote"
	ImportNodeImage     = "artNodeImage"
	ImportNodeDivider   = "artNodeDivider"
	ImportNodeTable     = "artNodeTable"
	ImportNodeContainer = "artImpContainer"

	ImportActionUnwrap      = "artImpActUnwrap"
	ImportActionDrop        = "artImpActDrop"
	ImportActionTrim        = "artImpActTrim"
	ImportActionPlaceholder = "artImpActionPh"

	TranslationsHeading   = "artTrHeading"
	TranslationsSaved     = "artTrSaved"
	TranslationsSavedNone = "artTrSavedNone"

	TranslationsFieldTitle   = "artTrTitle"
	TranslationsFieldBody    = "artTrBody"
	TranslationsFieldExcerpt = "artTrExcerpt"

	TranslationsErrPageChanged        = "ErrPageChanged"
	TranslationsErrRowCountMismatch   = "ErrRowNumDiff"
	TranslationsErrStorageUnavailable = "ErrStorageNA"
	TranslationsErrSourceChanged      = "ErrArtSrcChange"
	TranslationsErrSaveFailed         = "ErrSaveFail"
	TranslationsErrContextInvalid     = "ErrArtTrBadCtx"
	TranslationsErrNotTranslatable    = "ErrArtTrBlocked"
	TranslationsErrRichMismatch       = "ErrRichMismatch"
	TranslationsErrDepsMissing        = "ErrArtTrNoDeps"
	TranslationsErrCountFailed        = "ErrCountFailed"
	TranslationsErrListFailed         = "ErrListFailed"

	PublishOkPublished        = "artPublishOkPub"
	PublishOkUnpublished      = "artDraftOk"
	PublishOkRebuilt          = "artPubOkRebuilt"
	PublishOkURLUpdated       = "artPubURLDone"
	PublishOkSwitched         = "artSwitched"
	OkCatBulkPartial          = "artCatPartDel"
	PublishErrNoProject       = "ErrNoProj"
	PublishErrNoURLPath       = "ErrNoURLPath"
	PublishErrNoTemplatePick  = "ErrNoTplPick"
	PublishHintNoTemplate     = "artPubHintNoTpl"
	PublishErrUnavailable     = "ErrUnavailable"
	PublishErrDepsMissing     = "ErrDepsMiss"
	PublishErrNewPathRequired = "ErrNewPathNeed"
	PublishHintSaveFirst      = "artPubSaveFirst"
)
