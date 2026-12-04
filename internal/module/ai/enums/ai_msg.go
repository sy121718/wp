package aienums

import "go_wp/pkg/facing"

const (
	MsgSaved          = "MsgAISaved"
	MsgDeleted        = "MsgAIDeleted"
	MsgStatusChanged  = "MsgAIStChanged"
	MsgModelsSaved    = "MsgAIModelsSave"
	MsgModelsRestored = "MsgAIModelsBack"
	MsgModelsFetched  = "MsgAIModelsGot"

	MsgModelsFetchedDetail = "MsgAIModelList"

	MsgFabNoModel     = "aiFabNoModel"
	MsgFabEmptyInput  = "aiFabEmptyInput"
	MsgFabFailed      = "aiFabFailed"
	MsgFabTruncated   = "aiFabTruncated"
	MsgFabToolsPrefix = "aiFabTools"
	MsgFabToolsSuffix = "aiFabToolsUnit"
	MsgFabEmpty       = "aiFabEmpty"
	MsgFabThinkLabel  = "aiFabThinkLabel"

	MsgFabImageBadFormat = "aiFabBadImage"
	MsgFabImageTooMany   = "aiFabImgTooMany"
	MsgFabImageTooLarge  = "aiFabImageBig"

	ErrInvalidParam        = "ErrAIBadParam"
	ErrProviderNotFound    = "ErrAIProvMiss"
	ErrProviderKeyRequired = "ErrAINeedProv"
	ErrProviderKeyExists   = "ErrAIProvKeyDup"
	ErrDisplayNameRequired = "ErrAIDispNmNeed"

	ErrAPIKeyRequiredOnBaseURLChange = "ErrAIRekeyURL"
	ErrVersionRequired               = "ErrAINeedVer"
	ErrVersionConflict               = "ErrAIVerClash"
	ErrProtocolUnsupported           = "ErrAIProtoUnsup"
	ErrCipherUnavailable             = "ErrAICipherNA"
	ErrNoBuiltinModels               = "ErrAINoPreset"
	ErrBaseURLRequired               = "ErrAINeedURL"
	ErrModelIDRequired               = "ErrAINeedModel"
	ErrModelIDDuplicated             = "ErrAIModelIdDup"
	ErrModelsFetchFailed             = "ErrAIModelsFail"
	ErrEmbeddingFailed               = "ErrAIEmbedFail"

	ErrURLMalformed         = "ErrAIUrlBad"
	ErrURLSchemeUnsupported = "ErrAIURLScheme"
	ErrURLHostMissing       = "ErrAINoURLHost"
	ErrURLUnresolvable      = "ErrAIUrlNoDNS"
	ErrURLDenied            = "ErrAIUrlDenied"

	ErrUserRequired = "ErrAIUserNeed"

	ErrInternal = "ErrAIInternal"
)

// 界面 key（页面标题、导语）不在这里登记：它们由模板直接写 key + 中文兜底、用全局 t 取词。
// 这里只留要走 JSON 出口 message 的消息 key。
const (
	McpTokenRevokeDone = "aiTokRevokeDone"
	McpSwitchOnDone    = "aiMcpSwOnDone"
	McpSwitchOffDone   = "aiMcpSwOffDone"

	// MCP（JSON-RPC）的 error / content 字段是**给客户端看的文案**，不是错误事实：
	// 它是界面域的字符串，key 必须落在界面域，不能拿 ai.err.* 去当 message。
	// 词库里这两条已存在（543_ai_token_i18n.sql / 539_ai_session_tools_i18n.sql），
	// 这里只是给同一批文案一个界面域的 key。
	MsgMcpTokenInvalid  = "MsgMcpBadToken"
	MsgMcpToolRunFailed = "MsgMcpRunFail"
)

const (
	StatusDisabled = 0
	StatusEnabled  = 1
)

const (
	ProtocolOpenAIChatCompletions = "openai_chat_completions"
	ProtocolOpenAIResponses       = "openai_responses"
	ProtocolAnthropicMessages     = "anthropic_messages"
	ProtocolGeminiGenerateContent = "gemini_generate_content"
)

const (
	InputTypeText  = "text"
	InputTypeImage = "image"
)

type ProtocolOption struct {
	Value string
	Label string
}

var ProtocolOptions = []ProtocolOption{
	{ProtocolOpenAIChatCompletions, "OpenAI Chat Completions"},
	{ProtocolOpenAIResponses, "OpenAI Responses"},
	{ProtocolAnthropicMessages, "Anthropic Messages"},
	{ProtocolGeminiGenerateContent, "Gemini Generate Content"},
}

func IsSupportedProtocol(p string) bool {
	for _, o := range ProtocolOptions {
		if o.Value == p {
			return true
		}
	}
	return false
}

func ProtocolLabel(p string) string {
	for _, o := range ProtocolOptions {
		if o.Value == p {
			return o.Label
		}
	}
	return p
}

func Err(key string) error { return facing.New(key) }
