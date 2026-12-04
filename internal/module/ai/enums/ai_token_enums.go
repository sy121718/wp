package aienums

type TokenStatus int16

const (
	TokenStatusRevoked TokenStatus = 0

	TokenStatusActive TokenStatus = 1
)

const (
	ErrTokenNotFound = "ErrAITokenMiss"

	ErrTokenInvalid = "ErrAITokenBad"

	ErrTokenNameRequired = "ErrAINeedTokNm"

	ErrTokenScopeRequired = "ErrAINeedScopes"

	ErrTokenScopeUnknown = "ErrAITokScope"

	ErrTokenExpiredInPast = "ErrAITokExpPast"
)
