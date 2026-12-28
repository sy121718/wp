package support

import (
	"go/parser"
	"go/token"
	"testing"
)

func TestCredentialExposureRejectsDisguisedTokens(t *testing.T) {
	for _, tt := range []struct {
		pkg, decl string
		safe      bool
	}{
		{"ai", "type SessionTelemetryResp struct{ TotalTokens int64 `json:\"totalTokens\"` }", true},
		{"ai", "type SessionTelemetryResp struct{ TotalTokens string `json:\"totalTokens\"` }", false},
		{"ai", "type SessionTelemetryResp struct{ TotalTokens int64 `json:\"accessToken\"` }", false},
		{"ai", "type SessionTelemetryResp struct{ AccessToken int64 `json:\"accessToken\"` }", false},
		{"other", "type SessionTelemetryResp struct{ TotalTokens int64 `json:\"totalTokens\"` }", false},
		{"project", "type SiteDomainResp struct{ VerifyToken string `json:\"verifyToken\"` }", true},
		{"project", "type SiteDomainResp struct{ VerifyToken string `json:\"apiToken\"` }", false},
		{"ai", "type BrowserJobResp struct{ Token string `json:\"token\"` }", true},
		{"other", "type BrowserJobResp struct{ Token string `json:\"token\"` }", false},
		{"ai", "type BrowserJobResp struct{ Token string `json:\"apiToken\"` }", false},
		{"ai", "type BrowserJobResp struct{ Token int `json:\"token\"` }", false},
		{"ai", "type BrowserJobResp struct{ AccessToken string `json:\"token\"` }", false},
		{"cart", "type CheckoutQuoteResp struct{ QuoteToken string `json:\"quoteToken\"` }", true},
		{"other", "type CheckoutQuoteResp struct{ QuoteToken string `json:\"quoteToken\"` }", false},
		{"cart", "type CheckoutQuoteResp struct{ QuoteToken string `json:\"apiToken\"` }", false},
		{"cart", "type CheckoutQuoteResp struct{ QuoteToken int `json:\"quoteToken\"` }", false},
		{"cart", "type CheckoutQuoteResp struct{ AccessToken string `json:\"quoteToken\"` }", false},
		// 视图仍可按字段名映射 JSON 忽略的导出字段。
		{"sysconfig", "type CDNSettings struct{ CFAPIToken string `json:\"-\"` }", false},
	} {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "test.go", "package dto\n"+tt.decl, 0)
		if err != nil {
			t.Fatal(err)
		}
		got := scanDTOFile(fset, file, "internal/module/"+tt.pkg+"/dto/test.go", "test.go", defaultCredentialPatterns, defaultDTOExposureAllow)
		if (len(got) == 0) != tt.safe {
			t.Errorf("%s %s 检查结果 %v", tt.pkg, tt.decl, got)
		}
	}
}
