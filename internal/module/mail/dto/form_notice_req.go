package maildto

import presentationcontract "go_wp/internal/module/presentation/contract"

type FormNoticeInput = presentationcontract.FormNoticeInput

// RecoveryMailInput 是持久弃购步骤的一次营销发送，身份由调用方业务步骤/尝试提供。
type RecoveryMailInput struct {
	Identity string
	Request  SendTemplateReq
}
