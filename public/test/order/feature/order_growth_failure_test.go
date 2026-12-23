package feature

import (
	"errors"
	orderdto "go_wp/internal/module/order/dto"
	"gorm.io/gorm"
	"testing"
)

func TestCustomerGrowthTrendFailureIsNotZero(t *testing.T) {
	f := newOrderFixture(t)
	req := &orderdto.CustomerGrowthTrendReq{ProjectID: f.projectID, From: "2025-01-01", To: "2025-01-02", Grain: "day"}
	got, err := f.orders.CustomerGrowthTrendByRange(t.Context(), req)
	if err != nil || len(got.Points) != 2 || got.Points[0].OrderingCustomers != 0 {
		t.Fatalf("真实空数据应补两日零值 %+v %v", got, err)
	}
	failure := errors.New("growth read failure")
	var count, failAt int
	if err := f.db.Callback().Row().After("gorm:row").Register("test:growth", func(tx *gorm.DB) {
		count++
		if count == failAt {
			tx.AddError(failure)
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.db.Callback().Row().Remove("test:growth") })
	for failAt = 1; failAt <= 2; failAt++ {
		count = 0
		got, err := f.orders.CustomerGrowthTrendByRange(t.Context(), req)
		if !errors.Is(err, failure) || got != nil {
			t.Fatalf("第%d次读取失败未透传 %+v %v 查询数%d", failAt, got, err, count)
		}
	}
}
