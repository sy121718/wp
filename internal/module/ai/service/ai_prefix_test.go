package aiservice

import (
	"context"
	aidto "go_wp/internal/module/ai/dto"
	"testing"
)

func TestWirePrefixIsolation(t *testing.T) {
	ctx := WithOverview(context.Background(), 1, "p", "s")
	req := aidto.SendMessageReq{UserID: 1, ProviderKey: "a", Model: "deepseek-flash"}
	items := []aidto.SessionItem{{Seq: 1}}
	key, ok := prefixIdentity(ctx, req, 1, items)
	if !ok {
		t.Fatal("普通会话未启用前缀")
	}
	check := func(c context.Context, r aidto.SendMessageReq, id int64, history []aidto.SessionItem) {
		t.Helper()
		if k, valid := prefixIdentity(c, r, id, history); valid && k == key {
			t.Fatal("前缀未隔离")
		}
	}
	check(WithOverview(ctx, 1, "p", "s2"), req, 1, items)
	check(WithOverview(ctx, 1, "p2", "s"), req, 1, items)
	check(ctx, req, 2, items)
	check(ctx, req, 1, []aidto.SessionItem{{Seq: 2}})
	check(ctx, req, 1, []aidto.SessionItem{{Seq: 1, Folded: true}})
	for _, mutate := range []func(*aidto.SendMessageReq){
		func(r *aidto.SendMessageReq) { r.UserID++ },
		func(r *aidto.SendMessageReq) { r.ProviderKey = "b" },
		func(r *aidto.SendMessageReq) { r.ExecutionMode = "other" },
		func(r *aidto.SendMessageReq) { r.TurnAdvice = "private" },
		func(r *aidto.SendMessageReq) { r.Images = []string{"x"} },
	} {
		other := req
		mutate(&other)
		check(ctx, other, 1, items)
	}
}
