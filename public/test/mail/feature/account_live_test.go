package feature

import (
	"os"
	"strconv"
	"strings"
	"testing"

	maildto "go_wp/internal/module/mail/dto"
	mailmodel "go_wp/internal/module/mail/model"
	mailrender "go_wp/internal/module/mail/render"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/public/test/support"
)

func TestLiveAccountTestSend(t *testing.T) {
	host := os.Getenv("MAIL_LIVE_HOST")
	user := os.Getenv("MAIL_LIVE_USER")
	pass := os.Getenv("MAIL_LIVE_PASS")
	to := os.Getenv("MAIL_LIVE_TO")
	if host == "" || user == "" || pass == "" || to == "" {
		t.Skip("未设置 MAIL_LIVE_* 环境变量，跳过真实发送验证")
	}
	port := 587
	if value := os.Getenv("MAIL_LIVE_PORT"); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 65535 {
			t.Fatal("MAIL_LIVE_PORT 必须是有效端口")
		}
		port = n
	}
	portStr := os.Getenv("MAIL_LIVE_ENC")
	if portStr == "" {
		portStr = "starttls"
	}

	verifyAccountTestSend(t, &maildto.SaveAccountReq{
		Name: "实测账号", Purpose: "transactional", FromName: "系统通知",
		FromEmail: user, Host: host, Port: port, Username: user, Password: pass,
		Encryption: portStr, RatePerHour: 0,
	}, to)
}

// 用本地中继单独验证相同服务链路，不覆盖真实发信测试的启用条件。
func TestAccountTestSendLocalRelay(t *testing.T) {
	srv := startFakeSMTP(t)
	t.Setenv("GOWP_MAIL_SMTP_ALLOWED_HOSTS", "localhost")
	verifyAccountTestSend(t, &maildto.SaveAccountReq{
		Name: "本地测试", Purpose: "transactional", FromEmail: "sender@example.com",
		Host: "localhost", Port: srv.Port(), Encryption: "none",
	}, "recipient@example.com")
	if !strings.Contains(srv.LastMessage(), "recipient@example.com") {
		t.Fatal("测试邮件未送达本地中继")
	}
}

func verifyAccountTestSend(t *testing.T, req *maildto.SaveAccountReq, to string) {
	t.Helper()
	// 常规夹具强制使用占位 DNS，这里保留生产域名解析和出站策略。
	db := support.NewMigratedPGTestDB(t)
	svc := mailservice.NewService(db, testSecret, mailrender.Renderer{})
	ctx := t.Context()
	item, err := svc.CreateAccount(ctx, req)
	if err != nil {
		t.Fatalf("建账号失败: %v", err)
	}

	res, err := svc.TestSend(ctx, &maildto.TestSendReq{AccountID: item.ID, ToEmail: to})
	if err != nil {
		t.Fatalf("TestSend 调用失败: %v", err)
	}
	if !res.OK {
		t.Fatalf("测试发送失败 kind=%s", res.ErrorKind)
	}
	row, err := mailmodel.NewMailModel(db).GetAccount(ctx, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.To != to || row.LastCheckAt == nil || row.LastCheckError != nil {
		t.Fatal("测试收件人或账号检测结果不符")
	}
}
