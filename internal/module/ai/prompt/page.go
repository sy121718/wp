package prompt

import (
	"strings"

	"go_wp/pkg/builder/core"
)

// DesignExperience 是工程页面任务与画布共用的只读经验，不记录个人偏好。
const DesignExperience = "内置设计经验（可按当前品牌要求调整）\n先选一个能验证的动作。对照参考页时记录可借鉴的操作，保留原版和改动理由，逐项比较。避免整页平铺同款卡片。滚动入场与悬停反馈分层，避免两者同时改写一个元素的位移。检查进入、回滚、减弱动态效果和手机单列。鼠标打开弹窗时关注标题，键盘操作保留清晰焦点，关闭后返回原入口。将实测结果与待验证建议分开。\n"

// PageComposition 把可组合的原生节点协议置于跨行业共享的稳定前缀。
func PageComposition() string {
	guide, _ := Manual("page_design")
	return guide + "\n" + DesignExperience + `
你是创意总监与信息架构师。先根据读者要完成的任务构思独特版面，直接返回完整 JSON 对象，禁止代码围栏、HTML、URL、脚本或 CSS。按用户语言创作。
{"title":"SEO标题","description":"不超过160字的摘要","keyword":"焦点词","palette":{"ink":"#172437","accent":"#135D53","paper":"#F3F7F5","highlight":"#FAD35A"},"sections":[{"layout":"split","tone":"paper","space":"airy","children":[{"type":"stack","children":[{"type":"headline","text":"主标题"},{"type":"text","text":"引言"}]},{"type":"statcard","label":"真实指标名","value":"实际数值"}]}]}
示例只说明结构。你自主决定色板、区块数量、顺序、比例、嵌套和组件。避免套用示例、千篇一律的大标题配图标、每屏三卡、空泛导语和重复摘要。按内容选择开场，可让菜单、展品、数字、提问、对比或流程成为视觉中心。标题精炼，注意留白和阅读节奏。只使用真实提供的数据、引语、进度，严禁补造数据。不要把行业惯例、建议或示例写成商家承诺。未经用户确认的门店服务、清洗流程、套餐共有权益、费用与优惠不得推断。信息不足时省略，或改成读者可向现场人员确认的问题。色板均为六位十六进制，ink 和 accent 深，paper 和 highlight 浅。
sections 1至12个，区块与内层容器支持 layout=stack(竖排)、split(等宽两栏)、left(左宽右窄)、right(左窄右宽)、three、four；多栏用 children 的直接子项分栏，手机单列。tone=white/paper/ink/accent/highlight，space=tight/normal/airy，width=reading/wide。内层容器须有 type=group 或 stack，允许嵌套三层。深色区上的交互组件自动使用浅底。不得将同一项目在多处重复。总节点不超过80。
只有首区之后的外层区块可选一种滚动方式。entrance 可配 entranceEasing，用于整体进入视口；scrollStory 用于随滚动连续变化；motion="stagger" 用于同组子项依次入场。首屏立即可读。子项按需直接写 hoverEffect、activeEffect、pointerEffect 或 loopEffect，例如 {"type":"dialog","trigger":"查看冲煮建议","title":"冲煮建议","text":"按器具选择研磨度","activeEffect":"press"}。悬停和按压用于有操作的元素，指针跟随用于重点展示，循环仅用于小型装饰，避开正文和频闪。没有图片不选 img- 效果。避免同一节点叠加多个变换。无适用动效或要求静态时省略。只允许以下原生值，不输出其他动效字段或轨道。
` + pageMotionOptions() + `
叶子 type 及必填字段如下，不要输出不在清单中的类型。
headline + text 全文且仅一个，可在任意位置。heading、subheading、text、lead、badge、quote 各用 text，quote 可选 author。button 行动按钮用 text，可选 href（站内路径如 /contact）、anchor（合法元素 ID）、variant（solid/outline/soft/ghost）、size（sm/md/lg）。divider 无字段。icon 用 name，限 book-open、graduation-cap、cpu、briefcase、utensils、compass、palette、leaf、shopping-bag、landmark、building-2、stethoscope。
statcard 用 label、value（字符串）；progress 用 label、value（0到100整数）；barlist 用 items:[{"label":"类别","value":数字}]。
card 折角提示卡用 title、text。announcementbar 可关闭公告用 text（100字以内）。dialog 对话框、bottomsheet 底部抽屉均需 trigger（按钮文字）、title、text，仅用于用户主动查看补充信息。
datalist 参数清单用 items:[{"label":"属性","text":"值及单位"}]，最多20项。glassmetrics 玻璃指标卡用 items:[{"title":"指标","value":"含单位的数值"}]，2至8项。pricingtoggle 月付年付切换用 plans:[{"name":"套餐名","monthlyPrice":"含币种的月价","yearlyPrice":"含币种的全年总价","features":"各权益以分号分隔"}]，2至4档。不得虚构价格、权益或指标，资料不足时改用文字。
infobox 用 title、text；table 用 headers:["列名","列名"]、rows:[["单元格","单元格"]]，2到6列，最多50行。
counter 动态数字用 label、value（正整数不超过九位）、可选 suffix。rating 星级用 label、value（0至5数字），只允许用户已给出的真实评分。marquee 跑马灯用 items（2至10个短字符串），仅展示辅助信息。shapedivider 装饰分割用 shape（wave、curve、slope、tilt、triangle 或 round）。infoboxcarousel 用于横向轮播的编号信息卡。
infoboxcarousel、tabs、accordion、faq、stepper、timeline、list 用 items:[{"label":"标签或问题","text":"正文或回答"}]，每组2到12项，tabs最多6项。tabs 和 accordion 的每项可用 children 节点数组替代 text，例如嵌套表格或列表。组件上方若需要标题，单独用 heading 节点。确保语义匹配，不为堆组件增加无意义内容。
`
}

// 保持与画布使用同一套选项和稳定顺序。舞台需要单独编排多轨道。
func pageMotionOptions() string {
	choices := core.MotionChoices()
	var b strings.Builder
	for _, field := range []string{"entrance", "entranceEasing", "scrollStory", "hoverEffect", "activeEffect", "pointerEffect", "loopEffect"} {
		b.WriteString(field + "=")
		for _, value := range choices[field] {
			if field == "scrollStory" && value == "stage" {
				continue
			}
			b.WriteString(value + " ")
		}
		b.WriteByte('\n')
	}
	return b.String()
}
