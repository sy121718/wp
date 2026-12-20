package model_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	ordermodel "go_wp/internal/module/order/model"
	"go_wp/public/test/support"
)

func TestOrderListSourceSiteFilter(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	projectID := uuid.NewString()
	support.SeedProjectRow(t, db, projectID, "来源站点筛选用例")

	siteA := uuid.NewString()
	siteB := uuid.NewString()
	for _, s := range []struct {
		id, code, name string
		isDefault      bool
	}{
		{siteA, "site-a", "站点 A", true},
		{siteB, "site-b", "站点 B", false},
	} {
		if err := db.Exec(
			`INSERT INTO sites (id, project_id, code, name, status, is_default) VALUES (?, ?, ?, ?, 'active', ?)`,
			s.id, projectID, s.code, s.name, s.isDefault,
		).Error; err != nil {
			t.Fatalf("插入站点 %s 失败：%v", s.code, err)
		}
	}

	now := time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC)
	insertOrder := func(orderNo string, sourceSiteID *string, at time.Time) {
		t.Helper()
		if err := db.Exec(
			`INSERT INTO orders (project_id, source_site_id, order_no, status, total, attribution, create_time, update_time)
			 VALUES (?, ?, ?, 'paid', 1000, '{}'::jsonb, ?, ?)`,
			projectID, sourceSiteID, orderNo, at, at,
		).Error; err != nil {
			t.Fatalf("插入订单 %s 失败：%v", orderNo, err)
		}
	}
	insertOrder("ORD-SITE-A-1", &siteA, now)
	insertOrder("ORD-SITE-B-1", &siteB, now.Add(time.Minute))
	insertOrder("ORD-SITE-NONE-1", nil, now.Add(2*time.Minute))
	insertOrder("ORD-SITE-A-2", &siteA, now.Add(3*time.Minute))

	m := ordermodel.NewOrderModel(db)
	ctx := context.Background()

	cases := []struct {
		name         string
		sourceSiteID string
		wantNos      []string
	}{
		{
			name:         "all",
			sourceSiteID: "",
			wantNos:      []string{"ORD-SITE-A-2", "ORD-SITE-NONE-1", "ORD-SITE-B-1", "ORD-SITE-A-1"},
		},
		{
			name:         "siteA",
			sourceSiteID: siteA,
			wantNos:      []string{"ORD-SITE-A-2", "ORD-SITE-A-1"},
		},
		{
			name:         "siteA uppercase",
			sourceSiteID: strings.ToUpper(siteA),
			wantNos:      []string{"ORD-SITE-A-2", "ORD-SITE-A-1"},
		},
		{
			name:         "siteB",
			sourceSiteID: siteB,
			wantNos:      []string{"ORD-SITE-B-1"},
		},
		{
			name:         "none",
			sourceSiteID: ordermodel.OrderSourceSiteNone,
			wantNos:      []string{"ORD-SITE-NONE-1"},
		},
		{
			name:         "none case-insensitive",
			sourceSiteID: " NONE ",
			wantNos:      []string{"ORD-SITE-NONE-1"},
		},
		{
			name:         "invalid uuid returns empty",
			sourceSiteID: "not-a-uuid",
			wantNos:      []string{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			list, total, err := m.List(ctx, ordermodel.OrderFilter{
				ProjectID:    projectID,
				SourceSiteID: tc.sourceSiteID,
				Limit:        20,
			})
			if err != nil {
				t.Fatalf("List 失败：%v", err)
			}
			if int(total) != len(tc.wantNos) || len(list) != len(tc.wantNos) {
				t.Fatalf("total=%d len=%d, want %d (%v)", total, len(list), len(tc.wantNos), tc.wantNos)
			}
			for i, want := range tc.wantNos {
				if list[i].OrderNo != want {
					t.Errorf("list[%d].OrderNo = %q, want %q", i, list[i].OrderNo, want)
				}
			}
		})
	}

	// 验证分页与 id DESC 排序仍保持。
	page1, total, err := m.List(ctx, ordermodel.OrderFilter{
		ProjectID:    projectID,
		SourceSiteID: siteA,
		Offset:       0,
		Limit:        1,
	})
	if err != nil {
		t.Fatalf("分页第 1 页失败：%v", err)
	}
	if total != 2 || len(page1) != 1 || page1[0].OrderNo != "ORD-SITE-A-2" {
		t.Fatalf("page1 total=%d list=%+v", total, page1)
	}
	page2, total2, err := m.List(ctx, ordermodel.OrderFilter{
		ProjectID:    projectID,
		SourceSiteID: siteA,
		Offset:       1,
		Limit:        1,
	})
	if err != nil {
		t.Fatalf("分页第 2 页失败：%v", err)
	}
	if total2 != 2 || len(page2) != 1 || page2[0].OrderNo != "ORD-SITE-A-1" {
		t.Fatalf("page2 total=%d list=%+v", total2, page2)
	}
}
