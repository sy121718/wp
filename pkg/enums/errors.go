package enums

const (
	ErrSystemError   = "ErrSystemError"
	ErrDBQueryError  = "ErrDBQueryError"
	ErrCacheError    = "ErrCacheError"
	ErrInvalidParams = "sysErrBadParam"
	ErrInvalidBody   = "ErrInvalidBody"
	ErrNotFound      = "ErrNotFound"
)

const (
	ErrUnauthorized          = "ErrUnauthorized"
	ErrInvalidToken          = "ErrInvalidToken"
	ErrTokenExpired          = "ErrTokenExpired"
	ErrPermissionDenied      = "sysErrNoPerm"
	ErrRateLimited           = "ErrRateLimited"
	ErrRequestEntityTooLarge = "sysErrTooLarge"

	ErrEnvironmentAbnormal = "ErrEnvAbnormal"
	ErrAuthUnavailable     = "ErrAuthUnavail"
	ErrForcedLogout        = "ErrForcedLogout"
	ErrSessionExpired      = "ErrSessExpired"
	ErrUserInfoMissing     = "ErrUserInfoMiss"
	ErrAuthzNotReady       = "ErrAuthzUnready"
	ErrAuthzFailed         = "ErrAuthzFailed"
	ErrIdemKeyConflict     = "ErrIdemClash"
	ErrOpenAPIDomain       = "ErrOapiDom"
)

const (
	ErrUserNotFound    = "ErrUserNotFound"
	ErrUserExists      = "ErrUserExists"
	ErrInvalidPassword = "ErrBadPassword"
)

const (
	ErrUploadSystemError      = "ErrUplSystemErr"
	ErrUploadNotInitialized   = "ErrUplNotInit"
	ErrUploadProviderNotFound = "ErrUplProvMiss"
	ErrUploadConfigMissing    = "ErrUplCfgMiss"
	ErrUploadConfigInvalid    = "ErrUplConfigBad"
	ErrUploadFileEmpty        = "ErrUplFileEmpty"
	ErrUploadFileNameRequired = "ErrUplNameReq"
	ErrUploadWriteFailed      = "ErrUplWriteFail"
	ErrUploadRequestFailed    = "ErrUplReqFailed"
	ErrUploadTokenFailed      = "ErrUplTokenFail"
	ErrUploadResponseInvalid  = "ErrUplRespBad"
)
