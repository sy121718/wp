package userservice

import (
	"strings"
	"testing"

	userdto "go_wp/internal/module/user/dto"
	userenums "go_wp/internal/module/user/enums"
)

func TestValidateRegisterBareEmailAndLimits(t *testing.T) {
	if err := validateRegister("alice", "Alice <alice@example.com>", "password123"); err == nil || err.Error() != userenums.ErrEmailInvalid {
		t.Fatalf("带显示名的邮箱应被拒绝，实得 %v", err)
	}
	if err := validateRegister("alice", "alice@example.com ", "password123"); err == nil || err.Error() != userenums.ErrEmailInvalid {
		t.Fatalf("含尾随空格的邮箱应被拒绝，实得 %v", err)
	}
	longEmail := strings.Repeat("a", 95) + "@ex.com"
	if err := validateRegister("alice", longEmail, "password123"); err == nil || err.Error() != userenums.ErrEmailInvalid {
		t.Fatalf("超 100 字节的邮箱应被拒绝，实得 %v", err)
	}
	longPwd := strings.Repeat("p", 73)
	if err := validateRegister("alice", "alice@example.com", longPwd); err == nil || err.Error() != userenums.ErrInvalidParam {
		t.Fatalf("超 72 字节密码应被拒绝，实得 %v", err)
	}
	if err := validateRegister("alice", "alice@example.com", "password123"); err != nil {
		t.Fatalf("合法注册参数应通过，实得 %v", err)
	}
}

func TestValidateProfileFields(t *testing.T) {
	if err := validateProfileFields(&userdto.UpdateProfileReq{Gender: 3}); err == nil || err.Error() != userenums.ErrInvalidParam {
		t.Fatalf("非法 gender 应被拒绝，实得 %v", err)
	}
	if err := validateProfileFields(&userdto.UpdateProfileReq{Gender: -1}); err == nil || err.Error() != userenums.ErrInvalidParam {
		t.Fatalf("负值 gender 应被拒绝，实得 %v", err)
	}
	if err := validateProfileFields(&userdto.UpdateProfileReq{FirstName: strings.Repeat("a", 61)}); err == nil {
		t.Fatal("超长 firstName 应被拒绝")
	}
	if err := validateProfileFields(&userdto.UpdateProfileReq{Phone: strings.Repeat("1", 21)}); err == nil {
		t.Fatal("超长 phone 应被拒绝")
	}
	if err := validateProfileFields(&userdto.UpdateProfileReq{Locale: strings.Repeat("z", 17)}); err == nil {
		t.Fatal("超长 locale 应被拒绝")
	}
	if err := validateProfileFields(&userdto.UpdateProfileReq{Website: strings.Repeat("w", 256)}); err == nil {
		t.Fatal("超长 website 应被拒绝")
	}
	if err := validateProfileFields(&userdto.UpdateProfileReq{Gender: 2, FirstName: "Alice", Phone: "13800000000"}); err != nil {
		t.Fatalf("合法资料字段应通过，实得 %v", err)
	}
}
