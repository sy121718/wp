package feature

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"github.com/xuri/excelize/v2"
	orderdto "go_wp/internal/module/order/dto"
	projectservice "go_wp/internal/module/project/service"
	userhttp "go_wp/internal/module/user/inbound/http"
	userservice "go_wp/internal/module/user/service"
	"go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

type customerScores struct{ items []orderdto.CustomerRfmItem }

func (s customerScores) CustomerRfmByRange(_ context.Context, req *orderdto.CustomerRfmReq) (*orderdto.CustomerRfmResp, error) {
	n := int64(len(s.items))
	return &orderdto.CustomerRfmResp{ProjectID: req.ProjectID, From: req.From, To: req.To, Items: s.items, Customers: n, Total: n, Potential: n, Pagination: pagination.NewPage(n, 1, len(s.items))}, nil
}
func (s customerScores) CustomerRfmSegmentIDsByRange(context.Context, *orderdto.CustomerRfmSegmentIDsReq) (*orderdto.CustomerRfmSegmentIDsResp, error) {
	return &orderdto.CustomerRfmSegmentIDsResp{UserIDs: []int64{s.items[0].UserID}, Total: 1}, nil
}

func TestCustomerExportAndRFMBatch(t *testing.T) {
	e := newCustomerE2EEnv(t)
	scores := customerScores{}
	ids := make([]string, 121)
	for i := range ids {
		name := fmt.Sprintf("batch%03d", i)
		row := e.mkE2ECustomer(t, name, name+"@example.org", "姓名"+name, i%2)
		if i%2 == 0 {
			if err := e.users.UpdateFields(context.Background(), row.ID, map[string]any{"status": 0}); err != nil {
				t.Fatal(err)
			}
		}
		ids[i] = strconv.FormatUint(row.ID, 10)
		scores.items = append(scores.items, orderdto.CustomerRfmItem{UserID: int64(row.ID), Segment: "potential"})
	}
	page := userhttp.NewCustomerHandle(userservice.NewService(e.db, nil, "测试站"), userhttp.CustomerPageWiring{Projects: projectservice.NewService(e.db), Ports: userhttp.CustomerPagePorts{Rfm: scores}})
	e.engine.Group("").Page().GET("/admin/customers/rfm", page.CustomerRfmPage)
	if err := e.engine.Group("/admin/customers").BindViews(); err != nil {
		t.Fatal(err)
	}
	e.engine.Group("").Stream().GET("/scoped-export", page.CustomersExport)
	rfm := e.get(t, "/admin/customers/rfm?project="+e.project+"&limit=200")
	if rfm.Code != 200 {
		t.Fatalf("RFM 返回 %d", rfm.Code)
	}
	for i := range ids {
		name := fmt.Sprintf("batch%03d", i)
		if !strings.Contains(rfm.Body.String(), "姓名"+name) || !strings.Contains(rfm.Body.String(), name+"@example.org") {
			t.Fatalf("未填充客户 %s", name)
		}
	}
	const path = "/admin/customers/export?fields=id,email&format="
	for _, format := range []string{"json", "csv", "xlsx"} {
		w := e.get(t, path+format+"&keyword=batch&page=99&limit=1")
		if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Disposition"), "."+format) {
			t.Fatalf("下载失败 %s %d %v", format, w.Code, w.Header())
		}
		var rows [][]string
		switch format {
		case "json":
			var data []struct {
				ID    uint64 `json:"id"`
				Email string `json:"email"`
			}
			if err := jsonx.Unmarshal(w.Body.Bytes(), &data); err != nil {
				t.Fatal(err)
			}
			for _, row := range data {
				rows = append(rows, []string{strconv.FormatUint(row.ID, 10), row.Email})
			}
		case "csv":
			if !strings.HasPrefix(w.Header().Get("Content-Type"), "text/csv") || !bytes.HasPrefix(w.Body.Bytes(), []byte{0xef, 0xbb, 0xbf}) {
				t.Fatal("CSV 文本协议或 BOM 不正确")
			}
			records, err := csv.NewReader(bytes.NewReader(w.Body.Bytes()[3:])).ReadAll()
			if err != nil || len(records) == 0 || strings.Join(records[0], ",") != "ID,邮箱" {
				t.Fatalf("CSV 表头错误 %v", err)
			}
			rows = records[1:]
		case "xlsx":
			book, err := excelize.OpenReader(w.Body)
			if err != nil {
				t.Fatal(err)
			}
			records, err := book.GetRows("客户")
			book.Close()
			if err != nil || len(records) == 0 {
				t.Fatalf("XLSX 无法读取 %v", err)
			}
			rows = records[1:]
		}
		if len(rows) != len(ids) {
			t.Fatalf("%s 导出 %d 条，应为 %d", format, len(rows), len(ids))
		}
		for i, r := range rows {
			idx := len(ids) - 1 - i
			if len(r) != 2 || r[0] != ids[idx] || r[1] != fmt.Sprintf("batch%03d@example.org", idx) {
				t.Fatalf("%s 第 %d 行不一致 %v", format, i, r)
			}
		}
	}
	for _, raw := range []string{"", "0", "-1", "x", "1,,2", ids[0] + ",bad", "9223372036854775808", ids[0] + "&ids="} {
		w := e.get(t, path+"json&ids="+raw)
		if w.Code != http.StatusBadRequest || w.Header().Get("Content-Disposition") != "" {
			t.Fatalf("非法 ids=%q 未被拒绝 %d", raw, w.Code)
		}
	}
	for _, tc := range []struct {
		url  string
		want int
	}{
		{path + "json&status=1&ids=" + ids[0], 0},
		{"/scoped-export?format=json&rfm=vip&project=" + e.project + "&ids=" + ids[1], 0},
		{path + "json&ids=" + ids[1] + "," + ids[2] + "&ids=" + ids[1], 2},
		{path + "json&status=1", 60},
	} {
		w := e.get(t, tc.url)
		var rows []map[string]any
		if w.Code != 200 || jsonx.Unmarshal(w.Body.Bytes(), &rows) != nil {
			t.Fatalf("筛选请求返回 %d", w.Code)
		}
		want := tc.want
		if len(rows) != want {
			t.Fatalf("筛选 %s 返回 %d 条，应返回 %d", tc.url, len(rows), want)
		}
	}
}
