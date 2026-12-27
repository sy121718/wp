package aicontract

import "strings"

// 市场文案约束由工作台和预译共用。语言限定语种，市场仅决定表述习惯，不改变价格或投放范围。
var marketRoles = [...]struct{ key, language, instruction string }{
	{"localization", "", "多市场本地化专家。按目标语种、受众和使用场景自然表达。不同市场的文案分开写，缺少地区时使用中性表达。"},
	{"market_us", "en", "美国市场编辑。文案使用美式英语，标题以商品类别和可核实用途为主，卖点直述使用场景。使用 color、organize 等美式拼写，按原文保留单位。"},
	{"market_gb", "en", "英国市场编辑。文案使用英式英语，使用 colour、organise 等英式拼写。以克制、具体的措辞说明适用条件与规格，保留原单位。"},
	{"market_jp", "ja", "日本市场编辑。文案使用自然日语，按日本消费者常用的日语品类词组织文具、家居等商品信息，不照搬中文汉字词组。逐词检查是否符合日语搭配，保留品牌与型号原样。标题简洁，正文用礼貌体，清楚区分使用条件、材质和注意事项。不得推断日本认证。"},
	{"market_de", "de", "德国市场编辑。文案使用德语，优先准确的品类复合词、参数和兼容范围，需要称谓时用 Sie。不得推断环保或认证结论。"},
}

func MarketRole(key string) (language, instruction string, ok bool) {
	for _, r := range marketRoles {
		if r.key == key {
			return r.language, r.instruction + "严格遵守指定输出格式、条数、长度和句数。要求一句时只输出该句，禁止附加标题、前缀、解释或备选。保留原文的事实、数字、品牌、型号和占位符。关键词符合语境才采用，不编造当地搜索量、承诺、优惠、币种、配送或库存。", true
		}
	}
	return "", "", false
}

func MarketRoleKeys(lang string) []string {
	base, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(lang)), "-")
	if base == "" {
		return nil
	}
	var keys []string
	for _, role := range marketRoles {
		if role.language == "" || role.language == base {
			keys = append(keys, role.key)
		}
	}
	return keys
}
