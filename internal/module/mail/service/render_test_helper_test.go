package mailservice

import mailrender "go_wp/internal/module/mail/render"

// testRenderer 供 service 包内单测验证真实 Jet 模板渲染输出。
var testRenderer MailRenderer = mailrender.Renderer{}
