package mailservice

import (
	"testing"

	maildto "go_wp/internal/module/mail/dto"
)

func TestValidateAccountReqSMTPBoundary(t *testing.T) {
	badHosts := []string{
		"",
		"   ",
		"smtp.example.com\r\n",
		"smtp.example.com\x00",
		"smtp example.com",
		"smtp://smtp.example.com",
		"https://smtp.example.com",
		"smtp.example.com/path",
		"user@smtp.example.com",
		"smtp.example.com?x=1",
		"smtp.example.com#frag",
		"smtp.example.com:587",
	}
	for _, host := range badHosts {
		err := validateAccountReq(&maildto.SaveAccountReq{
			Name:      "SMTP",
			FromEmail: "a@example.com",
			Provider:  "smtp",
			Host:      host,
			Port:      587,
		}, true)
		if err == nil {
			t.Fatalf("创建 SMTP 账号应拒绝非法主机 %q", host)
		}
	}

	for _, port := range []int{-1, 0, 65536, 99999} {
		err := validateAccountReq(&maildto.SaveAccountReq{
			Name:      "SMTP",
			FromEmail: "a@example.com",
			Provider:  "smtp",
			Host:      "smtp.example.com",
			Port:      port,
		}, true)
		if err == nil {
			t.Fatalf("创建 SMTP 账号应拒绝非法端口 %d", port)
		}
	}

	// 更新时 Port=0 允许保持原端口，负数和越界端口仍拒绝。
	if err := validateAccountReq(&maildto.SaveAccountReq{
		Name:      "SMTP",
		FromEmail: "a@example.com",
		Provider:  "smtp",
		Host:      "smtp.example.com",
		Port:      0,
	}, false); err != nil {
		t.Fatalf("更新 SMTP 账号时 Port=0 应允许保留原端口，实际 %v", err)
	}
	for _, port := range []int{-1, 65536} {
		if err := validateAccountReq(&maildto.SaveAccountReq{
			Name:      "SMTP",
			FromEmail: "a@example.com",
			Provider:  "smtp",
			Host:      "smtp.example.com",
			Port:      port,
		}, false); err == nil {
			t.Fatalf("更新 SMTP 账号应拒绝越界端口 %d", port)
		}
	}

	// 合法公网域名及内网企业中继均须放行。
	goodHosts := []string{
		"smtp.example.com",
		"10.0.0.5",
		"192.168.1.25",
		"127.0.0.1",
		"smtp.corp.internal",
		"mail-relay.local",
		"::1",
		"[::1]",
	}
	for _, host := range goodHosts {
		if err := validateAccountReq(&maildto.SaveAccountReq{
			Name:      "Relay",
			FromEmail: "a@example.com",
			Provider:  "smtp",
			Host:      host,
			Port:      25,
		}, true); err != nil {
			t.Fatalf("应放行合法主机/内网中继 %q，实际报错 %v", host, err)
		}
	}
}
