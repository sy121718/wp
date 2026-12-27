package paymentdto

// ManualPaymentInstructions只交公开收款资料，不解密或返回网关凭据。
type ManualPaymentInstructions struct {
	Code, Title, Instructions string
	BankDetails               map[string]string
}
