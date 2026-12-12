//go:build uitest

package feature

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"

	presentationcontract "go_wp/internal/module/presentation/contract"
	productdto "go_wp/internal/module/product/dto"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/test/browser"
)

// 按录入值而非页面查询结果生成预期清单；付款只预占一件，尚未出库。
type densityRow struct {
	ID, Name, SKU, Path, Image, Order string
	Cents                             int64
	Stock                             int
}

func (f *storefront) densityProduct(t *testing.T, n int) densityRow {
	t.Helper()
	code := fmt.Sprintf("TS%03d", n)
	names := []string{"棉质短袖", strings.Repeat("轻薄透气纯棉宽松落肩圆领短袖", 4),
		"Relaxed fit cotton crew neck pocket T-shirt in midnight blue", strings.Repeat("AirCotton", 8), "城市限定版 Linen Blend 2026"}
	images := []string{"blue", "wide", "tall", "red", ""}
	index := (n - 1) % len(names)
	row := densityRow{Name: code + " " + names[index], SKU: "SKU-" + code, Stock: n * 11, Path: "/products/" + code,
		Cents: []int64{1234, 1, 987654321, 9999, 567}[index]}
	id, variant := f.addProduct(t, code, float64(row.Cents)/100, row.Stock)
	row.ID = id
	update := &productdto.UpdateReq{ProjectID: f.projectID, ID: id, Name: &row.Name}
	if images[index] != "" {
		row.Image = f.url + "/storage/" + images[index] + ".svg"
		update.Images = []string{row.Image}
	}
	_, err := f.products.Update(t.Context(), update)
	shopCheck(t, err)
	v := f.visitor(t, n)
	v.add(t, variant)
	r, err := v.checkout(t.Context(), "density-"+code)
	shopCheck(t, err)
	if r.Status != 200 || !r.Data.Paid || r.Data.Status != "paid" || r.Data.OrderNo == "" || r.Data.Total != row.Cents {
		t.Fatalf("%s 订单回执异常：HTTP %d %s %s，金额 %d", code, r.Status, r.Message, r.Data.Status, r.Data.Total)
	}
	row.Order = r.Data.OrderNo
	return row
}

// TestStorefrontDataVisual 在同一个已发布的空目录上逐批增加商品和订单，检查真实分页、筛选与排版。
func TestStorefrontDataVisual(t *testing.T) {
	f := newEmptyStorefront(t)
	pres := f.publish(t)
	rows := make([]densityRow, 0, 100)
	for _, count := range []int{0, 1, 10, 100} {
		var targets []presentationcontract.DetailTarget
		for len(rows) < count {
			row := f.densityProduct(t, len(rows)+1)
			rows = append(rows, row)
			targets = append(targets, presentationcontract.DetailTarget{EntityID: row.ID, DefaultPath: row.Path})
		}
		if len(targets) > 0 {
			shopCheck(t, pres.PublishDetails(t.Context(), f.projectID, "product", targets))
		}
		t.Run(fmt.Sprintf("rows-%d", count), func(t *testing.T) { f.checkDensity(t, rows) })
	}
}

func (f *storefront) checkDensity(t *testing.T, rows []densityRow) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	input, err := json.Marshal(rows)
	shopCheck(t, err)
	cmd := exec.CommandContext(ctx, "python3", "-B", f.script, f.url, f.projectID, "density")
	cmd.Stdin = bytes.NewReader(input)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%d 条数据浏览器失败：%v\n%s", len(rows), err, stderr.String())
	}
	var result struct {
		Samples []struct {
			Page, State, Theme string
			Width              int64
			Audit              browser.QualityReport
		}
	}
	shopCheck(t, json.Unmarshal(out, &result))
	// 每种视口分别检查访客页和两套后台主题，不用总数替代某个缺失的视口。
	want := map[string]int{"site": 1, "light": 4, "dark": 4}
	if len(rows) == 100 {
		// 商品中心 9 页，三张后台表各 5 页，主档整页；有筛选的列表再各测命中和空结果。
		want = map[string]int{"site": 9 + 2, "light": 3*(5+2) + 1, "dark": 3*(5+2) + 1}
	}
	seen := make(map[string]bool)
	counts := make(map[int64]map[string]int)
	for _, s := range result.Samples {
		name := fmt.Sprintf("storefront/%s-%d.png", s.State, s.Width)
		if seen[name] || want[s.Theme] == 0 || (s.Width != 375 && s.Width != 768 && s.Width != 1440) {
			t.Fatalf("重复或未知视觉样本：%s %s", s.Theme, name)
		}
		seen[name] = true
		if counts[s.Width] == nil {
			counts[s.Width] = make(map[string]int)
		}
		counts[s.Width][s.Theme]++
		if s.Audit.Coverage["space"] == 0 || s.Audit.Coverage["content"] == 0 {
			t.Errorf("%s %s 视觉采样为空", s.Page, s.State)
		}
		s.Audit.LogQuality(t, s.Page, s.Width, s.Theme, name)
	}
	for _, width := range []int64{375, 768, 1440} {
		for theme, n := range want {
			if got := counts[width][theme]; got != n {
				t.Errorf("%s %dpx 视觉样本：实测 %d，预期 %d", theme, width, got, n)
			}
		}
	}
}
