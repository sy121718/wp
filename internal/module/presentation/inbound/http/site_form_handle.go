package presentationhttp

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/gin-gonic/gin"

	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	"go_wp/pkg/binding"
	pageview "go_wp/pkg/view"
)

// SiteFormSubmittedTemplate 站点表单提交成功的结论片段：替换表单区域。
const SiteFormSubmittedTemplate = "fragments/site_form_submitted.html"

// SiteFormHandle 是站点表单提交的访客面处理器。
// 中间件（访客身份 + CSRF + 频率限制）由路由注册处给出；本文件只做
// 表单编码解析、字段装配与出口协议。
type SiteFormHandle struct {
	svc    presentationcontract.PresentationService
	pepper string
}

func NewSiteFormHandle(svc presentationcontract.PresentationService, pepper string) *SiteFormHandle {
	return &SiteFormHandle{svc: svc, pepper: pepper}
}

// Submit 接收标准表单编码：字段名来自表单声明白名单，服务端二次校验。
// 失败走 FailScene → 失败中间件按片段出口渲染 admin/errors/failure.html
//（单根 data-ui-error 形态，write-base 的 errorOf 认领进表单失败区）。
func (h *SiteFormHandle) Submit(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, err := h.parseSubmit(c)
	if err != nil {
		pageview.FailParam(c, "presentation")
		return
	}
	if err := h.svc.SubmitSiteForm(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, "presentation", err)
		return
	}
	pageview.RenderFragment(c, SiteFormSubmittedTemplate, nil)
}

// parseSubmit 绑定协议字段并装配提交请求：表单正文键集 = 全部提交键减去
// 协议键（project / page_path）；字段白名单在 service 侧核对。
func (h *SiteFormHandle) parseSubmit(c *gin.Context) (*presentationdto.SiteFormSubmitReq, error) {
	var head presentationdto.SiteFormSubmitForm
	if _, err := binding.ParseForm[presentationdto.SiteFormSubmitForm](c); err != nil {
		return nil, err
	}
	fields := map[string]string{}
	for name, values := range c.Request.PostForm {
		if name == "project" || name == "page_path" {
			continue
		}
		if len(values) > 0 {
			fields[name] = strings.TrimSpace(values[len(values)-1])
		}
	}
	return &presentationdto.SiteFormSubmitReq{
		ProjectID: strings.TrimSpace(head.Project),
		PagePath:  strings.TrimSpace(head.Page),
		Locale:    requestLocale(c),
		IPHash:    h.hashIP(c.ClientIP()),
		Fields:    fields,
	}, nil
}

// hashIP 与 analytics/comments 同口径：pepper + sha256，取前 16 字节 hex。
// 不存明文 IP，哈希只用于防刷窗口计数。
func (h *SiteFormHandle) hashIP(ip string) string {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(h.pepper + "\x00" + ip))
	return hex.EncodeToString(sum[:16])
}

func requestLocale(c *gin.Context) string {
	// 语言事实由请求作用域注入的取词层持有；这里只取 Accept-Language 首选
	// 的主标签做记录（zh / en），不驱动文案 —— 文案出口已按请求语言取词。
	accept := strings.TrimSpace(c.GetHeader("Accept-Language"))
	if accept == "" {
		return ""
	}
	first := strings.SplitN(accept, ",", 2)[0]
	first = strings.TrimSpace(strings.SplitN(first, ";", 2)[0])
	if len(first) > 16 {
		first = first[:16]
	}
	return first
}
