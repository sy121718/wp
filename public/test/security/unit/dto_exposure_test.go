package unit

import (
	"reflect"
	"testing"

	admindto "go_wp/internal/module/admin/dto"
	aidto "go_wp/internal/module/ai/dto"
	maildto "go_wp/internal/module/mail/dto"
	projectdto "go_wp/internal/module/project/dto"
	userdto "go_wp/internal/module/user/dto"
	"go_wp/public/test/support"
)

func TestDTOsExposeNoCredentialFields(t *testing.T) {
	support.AssertNoCredentialFieldsInDTOs(t, support.DTOExposureOptions{
		// CustomerCreateResp.Password 是「管理员新建客户时系统生成并当场显示一次」的初始密码：
		// 它就是这次操作的结果，必须回给页面，之后再不可读（只有哈希入库）。
		// 新增项要写清「为什么必须回给前端」。
		Allow: map[string]string{
			"CustomerCreateResp.Password":             "新建客户时一次性显示的初始密码（仅本次响应，库里只有哈希）",
			"MailAccountFormPageResp.HasCipherSecret": "只是「密钥配没配」的布尔事实，不含密钥本身",
			"AccountsPageResp.HasCipherSecret":        "只是「密钥配没配」的布尔事实，不含密钥本身",
		},
	})
}

func TestCriticalResponseDTOExposure(t *testing.T) {
	support.AssertNoCredentialFields(t,
		reflect.TypeOf(aidto.SessionContextStatusResp{}),
		reflect.TypeOf(aidto.WorkbenchCompactResp{}),
		reflect.TypeOf(aidto.SessionTelemetryResp{}),
		reflect.TypeOf(aidto.WorkbenchExportCallItem{}),
		reflect.TypeOf(projectdto.SiteDomainResp{}),
		reflect.TypeOf(projectdto.SiteDomainCheckResp{}),
		reflect.TypeOf(maildto.AccountItem{}),
		reflect.TypeOf(maildto.TestSendResp{}),
		reflect.TypeOf(admindto.AdminItem{}),
		reflect.TypeOf(admindto.AdminDetailResp{}),
		reflect.TypeOf(admindto.AdminProfileResp{}),
		reflect.TypeOf(admindto.AdminLoginResp{}),
		reflect.TypeOf(userdto.CustomerResp{}),
		reflect.TypeOf(userdto.CustomerListResp{}),
		reflect.TypeOf(userdto.CustomerCounters{}),
		reflect.TypeOf(userdto.CustomerStatusResp{}),
		reflect.TypeOf(userdto.CustomerUnlockResp{}),
	)
}
