package feature

import (
	"context"
	d "go_wp/internal/module/businessentity/dto"
	bs "go_wp/internal/module/businessentity/service"
	"go_wp/pkg/facing"
	"testing"
)

func TestFoundationRejectsMissingDependencies(t *testing.T) {
	if _, err := bs.NewService(bs.Deps{}); err == nil {
		t.Fatal("缺失基础依赖必须拒绝")
	}
}
func TestFoundationRejectsInvalidCapabilities(t *testing.T) {
	for _, c := range []d.Capability{"", "admin", "reserve"} {
		if c.Valid() {
			t.Fatalf("无效能力被接受 %q", c)
		}
	}
	for _, c := range []d.Capability{d.View, d.Edit, d.Launch, d.Stock} {
		if !c.Valid() {
			t.Fatalf("明确能力失效 %q", c)
		}
	}
}
func TestFoundationCapabilityMatrix(t *testing.T) {
	tests := []struct {
		k    string
		c    d.Capability
		want bool
	}{{"product", d.View, true}, {"article", d.Launch, true}, {"product", d.Stock, false}, {"warehouse", d.Stock, true}, {"warehouse", d.Edit, false}, {"media", d.Launch, false}, {"translation", d.Edit, true}, {"unknown", d.View, false}}
	for _, v := range tests {
		if got := d.ResourceCapability(v.k, v.c); got != v.want {
			t.Fatalf("%s/%s=%v", v.k, v.c, got)
		}
	}
}

func TestFoundationRejectsInputsBeforeDatabase(t *testing.T) {
	s := &bs.Service{}
	ctx := context.Background()
	if err := s.Require(ctx, d.AccessRequest{}); err == nil {
		t.Fatal("空资源集合不能代表全资源")
	}
	if err := s.WithinSubjectTx(ctx, "bad", nil); err == nil {
		t.Fatal("非法主体范围未拒绝")
	}
	if err := s.SetResourceGrantsTx(ctx, nil, d.ResourceGrantChange{}); err == nil {
		t.Fatal("空事务授权未拒绝")
	}
	if _, err := s.CreateSubject(ctx, nil); err == nil {
		t.Fatal("空请求未拒绝")
	}
	if _, err := s.ListGovernance(ctx, &d.SubjectQuery{Limit: 101}); err == nil {
		t.Fatal("无界目录未拒绝")
	}
}

func TestFoundationDirectoryDefaultLimitRejectsSystemInsteadOfInput(t *testing.T) {
	s := &bs.Service{}
	_, err := s.ListGovernance(context.Background(), &d.SubjectQuery{})
	if err == nil || facing.KeyOf(err) != "ErrEntityActor" {
		t.Fatalf("默认Limit应归一后核验身份: %v", err)
	}
}
