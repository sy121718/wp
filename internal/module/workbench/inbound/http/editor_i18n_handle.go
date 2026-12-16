package workbenchhttp

import "go_wp/pkg/i18n"

// editorI18nKeys 是编辑器前端经 meta.i18n 消费的界面词条 key。
// 只登记前端实际用 wbText(key, fallback) 取词的语义 key；新增调用时同步登记。
var editorI18nKeys = []string{
	"pageHeadingLink",
	"wbEditorDests",
	"wbEditorDefFlow",
	"wbCurrentFlow",
	"wbCurrentTarget",
	"wbTargetsLoad",
	"wbPreviewFirst",
	"wbTargetUnavail",
	"wbTgtReselect",
	"wbTargetsPart",
	"wbEditorTgtsNil",
	"wbTargetsFailed",
	"ufRetry",
	"wbCanvasPage",
	"wbEditorPres",
	"wbThemeUndo",
	"wbThemeRevert",
	"wbThemeDiff",
}

// editorI18nDict 返回当前编辑语种下已装载的词典：只下发词库命中的 key，
// 缺词或未入 lang 时前端回落调用处的 fallback。
func editorI18nDict(lang string) map[string]string {
	tr := i18n.TranslatorFor(lang)
	out := make(map[string]string, len(editorI18nKeys))
	for _, key := range editorI18nKeys {
		if !tr.Has(key) {
			continue
		}
		if v := tr.T(key, ""); v != "" && v != key {
			out[key] = v
		}
	}
	return out
}
