package userservice

import (
	userenums "go_wp/internal/module/user/enums"
	usermodel "go_wp/internal/module/user/model"
	"testing"
	"time"
)

func TestCustomerActionEligibility(t *testing.T) {
	now := time.Now()
	future := now.Add(time.Second)
	e := &usermodel.UserEntity{Status: userenums.StatusActive, LockedUntilTime: &future}
	r := toCustomerResp(e, now)
	if !r.Actionable || r.NextStatus != userenums.StatusDisabled || !r.CanUnlock || !r.CanClearFailures {
		t.Fatal("锁定的有效客户动作错误")
	}
	e.Status = userenums.StatusDisabled
	e.LoginFailureCount = 1
	r = toCustomerResp(e, future)
	if !r.Actionable || r.NextStatus != userenums.StatusActive || r.CanUnlock || !r.CanClearFailures {
		t.Fatal("已到期的锁只需清除失败记录")
	}
	e.Status = userenums.StatusPending
	e.LoginFailureCount = 0
	r = toCustomerResp(e, future)
	if r.Actionable || r.CanUnlock || r.CanClearFailures {
		t.Fatal("待激活且无失败记录时不应有动作")
	}
}
