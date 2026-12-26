package enums

import (
	"net/http"

	"go_wp/pkg/facing"
)

// Err 声明公共请求错误的默认状态。认证错误由 AuthError 处理。
func Err(key string) error {
	err := facing.New(key)
	switch key {
	case ErrInvalidParams:
		return facing.WithStatus(err, http.StatusBadRequest)
	case ErrNotFound:
		return facing.WithStatus(err, http.StatusNotFound)
	case ErrRequestEntityTooLarge:
		return facing.WithStatus(err, http.StatusRequestEntityTooLarge)
	case ErrSystemError:
		return facing.WithStatus(err, http.StatusInternalServerError)
	}
	return err
}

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
