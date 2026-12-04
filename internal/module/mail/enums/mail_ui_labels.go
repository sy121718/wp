package mailenums

type LabelPair struct {
	Key      string
	Fallback string
}

type AutomationNodeTypeOption struct {
	Value string
	Label LabelPair
	Hint  LabelPair
}

var AutomationNodeOutlets = map[string][]string{
	"trigger":            {"next"},
	"delay":              {"next"},
	"email":              {"next"},
	"tag":                {"next"},
	"webhook":            {"next"},
	"filter":             {"yes", "no"},
	"branch":             {"yes", "no"},
	"list_status_branch": {"not_in_list", "active", "non_active"},
	"end":                {},
}

func AutomationNodeTypeOutlets(nodeType string) []string {
	outlets, ok := AutomationNodeOutlets[nodeType]
	if !ok {
		return nil
	}
	return outlets
}

var AutomationNodeTypes = []AutomationNodeTypeOption{
	{
		Value: "trigger",
		Label: LabelPair{"mlNodeTrigLabel", "入口"},
		Hint:  LabelPair{"mlNodeTrigHint", "流程从这里开始，不需要参数"},
	},
	{
		Value: "delay",
		Label: LabelPair{"mlDelayLabel", "等待"},
		Hint:  LabelPair{"mlNodeDelayHint", "等待若干分钟再继续"},
	},
	{
		Value: "email",
		Label: LabelPair{"mlEmailLabel", "发邮件"},
		Hint:  LabelPair{"mlNodeEmailHint", "用某个邮件模板发一封信"},
	},
	{
		Value: "filter",
		Label: LabelPair{"mlNodeLabel", "条件分支"},
		Hint:  LabelPair{"mlNodeHint", "条件满足走 yes，不满足走 no"},
	},
	{
		Value: "list_status_branch",
		Label: LabelPair{"mlListBrLabel", "按订阅状态分流"},
		Hint:  LabelPair{"mlListBrHint", "已订阅 / 待确认 / 不在名单，各走一条"},
	},
	{
		Value: "ab_test",
		Label: LabelPair{"mlABTestLabel", "A/B 分流"},
		Hint:  LabelPair{"mlABTestHint", "按权重把联系人分到不同变体（2–5 个，权重和 100）"},
	},
	{
		Value: "webhook",
		Label: LabelPair{"mlWebhookLabel", "回调"},
		Hint:  LabelPair{"mlWebhookHint", "向一个 https 地址发 POST（内网地址会被拒绝）"},
	},
	{
		Value: "tag",
		Label: LabelPair{"mlNodeTagLabel", "打标签"},
		Hint:  LabelPair{"mlNodeTagHint", "给联系人加标签或减标签"},
	},
	{
		Value: "end",
		Label: LabelPair{"mlNodeEndLabel", "结束"},
		Hint:  LabelPair{"mlNodeEndHint", "流程到此结束，不需要参数"},
	},
}

var AutomationCanvasEmailDisabled = LabelPair{
	Key:      "mlCanvasMailOff",
	Fallback: "先在「发信账号」里配置一个营销用途的 SMTP，再回来加发信节点",
}

type AutomationTriggerOption struct {
	Value string
	Label LabelPair
}

var AutomationTriggers = []AutomationTriggerOption{
	{"manual", LabelPair{"mlTrigManual", "手工添加（后台选人加入）"}},
	{"contact_created", LabelPair{"mlTrigCtCreated", "新联系人产生"}},
	{"contact_subscribed", LabelPair{"mlTrigCtSub", "变为已订阅"}},
	{"email_opened", LabelPair{"mlTrigEmailOpen", "打开过营销邮件"}},
	{"email_clicked", LabelPair{"mlTrigMailClick", "点击过营销链接"}},
	{"tag_added", LabelPair{"mlTrigTagAdded", "被打上某个标签"}},
	{"contact_unsubscribed", LabelPair{"mailTrgUnsub", "全部退订"}},
	{"segment_joined", LabelPair{"mailTrgSegJoin", "加入分群"}},
}

var AutomationRowNone = LabelPair{"mlAutoEditNone", "（不用这行）"}

const TestMailHTMLKey = "mlTestMailHtml"

var (
	PageTitleAccounts = LabelPair{"mlAccHeading", "发信账号"}

	PageTitleCampaignReport = LabelPair{"mlCampHeading", "活动报表"}

	PageTitleAutomation = LabelPair{"mlAutoHeading", "自动化流程"}

	PageTitleAutomationRun = LabelPair{"mlRunUIHeading", "实例排障"}

	PageTitleTemplateEditor = LabelPair{"mlTplEdTitle", "模板编辑器"}

	PageTitleAutomationCanvas = LabelPair{"mlCanvasTitle", "流程画布"}

	PageTitleTemplates = LabelPair{"mlTplHeading", "邮件模板"}

	PageTitleContacts = LabelPair{"mlMktCtHeading", "联系人"}

	PageTitleCampaigns = LabelPair{"mlCampsHeading", "群发活动"}

	PageTitleAutomationRuns = LabelPair{"mlAutoRunsHead", "运行实例（排障）"}
)
