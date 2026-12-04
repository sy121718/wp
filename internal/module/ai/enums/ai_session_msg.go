package aienums

const (
	MsgSessionAppended = "MsgAISessAdded"
	MsgSessionRenamed  = "MsgAISessRename"
	MsgSessionFolded   = "MsgAISessFolded"

	MsgSessionSent = "MsgAISessSent"

	ErrSessionNotFound   = "ErrAISessMiss"
	ErrSessionKeyMissing = "ErrAINeedSess"
	ErrSessionArchived   = "ErrAISessArch"
	ErrSessionConflict   = "ErrAISessClash"

	ErrSessionProviderMismatch = "ErrAISessProv"
	ErrEventKindInvalid        = "ErrAIBadEvtKind"
	ErrEventContentEmpty       = "ErrAIEmptyEvent"
	ErrFoldRangeInvalid        = "ErrAIBadFoldRng"
	ErrFoldSummaryEmpty        = "ErrAIFoldEmpty"

	ErrSessionChatUnavailable = "ErrAISessChatNA"

	ErrSessionChatInputRequired = "ErrAINeedInput"

	ErrSessionChatModelRequired = "ErrAINeedChatMD"

	ErrSessionChatEmptyReply = "ErrAIEmptyReply"

	ErrSessionToolRoundsExceeded = "ErrAIToolRounds"

	ErrToolForbidden = "ErrAIToolDenied"

	ErrToolRunFailed = "ErrAIToolRun"
)
