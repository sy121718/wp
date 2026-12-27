package export

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/view"
	"go_wp/pkg/web"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

type sampleRow struct {
	ID     string
	Title  string
	Price  float64
	Stock  int
	Images []string
}

func sampleCols() []Column[sampleRow] {
	return []Column[sampleRow]{
		{Key: "id", Label: "ID", Extract: func(r sampleRow) any { return r.ID }},
		{Key: "title", Label: "标题", Extract: func(r sampleRow) any { return r.Title }},
		{Key: "price", Label: "价格", Extract: func(r sampleRow) any { return r.Price }},
		{Key: "stock", Label: "库存", Extract: func(r sampleRow) any { return r.Stock }},
		{Key: "images", Label: "图片", Extract: func(r sampleRow) any { return r.Images }},
	}
}

func TestResolveColumns(t *testing.T) {
	all := sampleCols()

	// 空参数默认全选
	got, err := ResolveColumns(all, nil)
	if err != nil || len(got) != len(all) {
		t.Fatalf("默认应返回全部列: got=%d err=%v", len(got), err)
	}

	// 支持逗号分隔、去重、保留顺序并忽略未知列
	got, err = ResolveColumns(all, []string{"title,unknown", "price,title"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 2 || got[0].Key != "title" || got[1].Key != "price" {
		t.Fatalf("意外的列顺序: %+v", got)
	}

	// 全是未知列应明确报错
	if _, err := ResolveColumns(all, []string{"nope"}); !errors.Is(err, ErrEmptyFields) {
		t.Fatalf("期望 ErrEmptyFields, got %v", err)
	}
}

func TestWriteXLSXRoundTripAndFormulaGuard(t *testing.T) {
	cols := sampleCols()
	rows := []sampleRow{
		{ID: "p1", Title: "=SUM(A1:A2)", Price: 19.5, Stock: 42, Images: []string{"https://example.com/a.jpg", "https://example.com/b.jpg"}},
	}
	var buf bytes.Buffer
	if err := WriteXLSX(&buf, "商品/导出:清单", cols, rows); err != nil {
		t.Fatalf("WriteXLSX failed: %v", err)
	}

	f, err := excelize.OpenReader(&buf)
	if err != nil {
		t.Fatalf("OpenReader failed: %v", err)
	}
	defer func() { _ = f.Close() }()

	sheet := f.GetSheetName(0)
	gotRows, err := f.GetRows(sheet)
	if err != nil {
		t.Fatalf("GetRows failed: %v", err)
	}
	if len(gotRows) != 2 {
		t.Fatalf("期望 2 行（表头+1数据行），got %d", len(gotRows))
	}
	if gotRows[0][1] != "标题" {
		t.Fatalf("表头不符: %q", gotRows[0][1])
	}
	if gotRows[1][1] != "'=SUM(A1:A2)" {
		t.Fatalf("公式注入应被前置单引号转义: %q", gotRows[1][1])
	}
	if gotRows[1][4] != "https://example.com/a.jpg, https://example.com/b.jpg" {
		t.Fatalf("多图 URL 应以逗号拼接: %q", gotRows[1][4])
	}
}

func TestWriteJSONPreservesTypesAndImagesArray(t *testing.T) {
	cols, _ := ResolveColumns(sampleCols(), []string{"id", "price", "images"})
	rows := []sampleRow{
		{ID: "p1", Price: 19.5, Images: []string{"https://example.com/a.jpg"}},
	}
	var buf bytes.Buffer
	if err := WriteJSON(&buf, cols, rows); err != nil {
		t.Fatalf("WriteJSON failed: %v", err)
	}
	var decoded []map[string]any
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, buf.String())
	}
	if len(decoded) != 1 || decoded[0]["id"] != "p1" || decoded[0]["price"] != 19.5 {
		t.Fatalf("unexpected decoded payload: %+v", decoded)
	}
	imgs, ok := decoded[0]["images"].([]any)
	if !ok || len(imgs) != 1 || imgs[0] != "https://example.com/a.jpg" {
		t.Fatalf("JSON 图片字段应保持数组: %+v", decoded[0]["images"])
	}
}

func TestSetDownloadHeaders(t *testing.T) {
	rec := httptest.NewRecorder()
	SetDownloadHeaders(rec, "商品列表", FormatXLSX)
	ct := rec.Header().Get("Content-Type")
	cd := rec.Header().Get("Content-Disposition")
	if !strings.Contains(ct, "spreadsheetml") {
		t.Fatalf("unexpected Content-Type: %q", ct)
	}
	if !strings.Contains(cd, "attachment;") || !strings.Contains(cd, "filename*=UTF-8''") {
		t.Fatalf("unexpected Content-Disposition: %q", cd)
	}
	if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("缺少安全下载响应头")
	}
}

func TestWriteCSVAndFormulaGuard(t *testing.T) {
	if f, err := ParseFormat("csv"); err != nil || f != FormatCSV {
		t.Fatalf("ParseFormat(csv) 异常: f=%q err=%v", f, err)
	}
	rec := httptest.NewRecorder()
	SetDownloadHeaders(rec, "评论列表", FormatCSV)
	if !strings.Contains(rec.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("unexpected CSV Content-Type: %q", rec.Header().Get("Content-Type"))
	}

	cols := sampleCols()
	rows := []sampleRow{
		{ID: "c1", Title: "=SUM(A1:A2)", Price: 5, Stock: 1, Images: []string{"a", "b"}},
	}
	var buf bytes.Buffer
	if err := WriteCSV(&buf, cols, rows); err != nil {
		t.Fatalf("WriteCSV failed: %v", err)
	}
	raw := buf.Bytes()
	if !bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("WriteCSV 应写入 UTF-8 BOM")
	}
	parsed, err := csv.NewReader(bytes.NewReader(raw[3:])).ReadAll()
	if err != nil {
		t.Fatalf("CSV parse failed: %v", err)
	}
	if len(parsed) != 2 || parsed[0][1] != "标题" || parsed[1][1] != "'=SUM(A1:A2)" {
		t.Fatalf("CSV 内容或公式防护不符: %+v", parsed)
	}
}

func TestExportInputErrorsPreserveStatusAndHideDiagnostics(t *testing.T) {
	_, formatErr := ParseFormat("unsupported-format")
	_, fieldsErr := ResolveColumns(sampleCols(), []string{"unknown"})
	for _, tc := range []struct{ err, target error }{
		{formatErr, ErrUnsupportedFormat}, {fieldsErr, ErrEmptyFields},
		{fmt.Errorf("导出失败: %w", ErrTooManyRows), ErrTooManyRows},
	} {
		if status, ok := facing.StatusOf(tc.err); !ok || status != http.StatusBadRequest || !errors.Is(tc.err, tc.target) || facing.IsBusinessError(tc.err) {
			t.Errorf("导出参数错误应保留 400 和原始错误标识，诊断不能成为业务消息，实际 %v", tc.err)
		}
	}
}

func TestDownloadPreservesPrivateCachePolicy(t *testing.T) {
	rec := httptest.NewRecorder()
	rec.Header().Set("Cache-Control", "private, no-store")
	SetDownloadHeaders(rec, "列表", FormatCSV)
	if got := rec.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("下载丢失私有策略: %q", got)
	}
}

func TestClearDownloadHeadersKeepsResponsePolicy(t *testing.T) {
	for _, tc := range []struct{ before, want string }{
		{"", "no-store"},
		{"private, no-store", "private, no-store"},
		{"no-store, no-cache, must-revalidate, private", "no-store, no-cache, must-revalidate, private"},
	} {
		rec := httptest.NewRecorder()
		if tc.before != "" {
			rec.Header().Set("Cache-Control", tc.before)
		}
		SetDownloadHeaders(rec, "列表", FormatCSV)
		ClearDownloadHeaders(rec)
		h := rec.Header()
		if h.Get("Content-Disposition") != "" || h.Get("Content-Type") != "" || h.Get("Cache-Control") != tc.want || h.Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("导出失败应恢复错误响应类型并保留策略 %q，实际 %v", tc.want, h)
		}
	}
}

func TestServeClearsHeadersBeforeWriteAndHandlesSuccess(t *testing.T) {
	cols := sampleCols()
	goodRows := []sampleRow{{ID: "p1", Title: "示例", Price: 12.5, Stock: 3}}
	for _, format := range []string{FormatCSV, FormatJSON, FormatXLSX} {
		t.Run("ok-"+format, func(t *testing.T) {
			r := web.New(nil)
			view.InstallOnRouter(r)
			r.Stream().GET("/export", web.NoStore, func(c *web.Ctx) (web.Result, error) {
				return Serve(c, "test", "demo", "示例", format, cols, goodRows)
			})
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/export", nil))
			if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
				t.Fatalf("format=%s 导出失败：%d len=%d", format, rec.Code, rec.Body.Len())
			}
			if !strings.Contains(rec.Header().Get("Content-Disposition"), "attachment;") {
				t.Fatalf("format=%s 缺少 attachment 头：%q", format, rec.Header().Get("Content-Disposition"))
			}
		})
	}

	tooMany := make([]sampleRow, MaxRows+1)
	r := web.New(nil)
	view.InstallOnRouter(r)
	r.Stream().GET("/export", web.NoStore, func(c *web.Ctx) (web.Result, error) {
		return Serve(c, "test", "demo", "示例", FormatCSV, cols, tooMany)
	})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/export", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("超限导出应返回 400，实际 %d", rec.Code)
	}
	if rec.Header().Get("Content-Disposition") != "" || strings.Contains(rec.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("写前失败应清理下载头：%v", rec.Header())
	}
	if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("写前失败应保留保护头：%v", rec.Header())
	}
}

func TestServeXLSXSheetsMultiSheetAndDedupe(t *testing.T) {
	cols := sampleCols()
	sheets := []Sheet[sampleRow]{
		{Name: "主仓", Rows: []sampleRow{{ID: "p1", Title: "红茶", Price: 10, Stock: 2}}},
		{Name: "分仓/A:B", Rows: []sampleRow{{ID: "p2", Title: "绿茶", Price: 20, Stock: 5}}},
		{Name: "分仓/A:B", Rows: []sampleRow{{ID: "p3", Title: "白茶", Price: 30, Stock: 8}}},
	}
	r := web.New(nil)
	view.InstallOnRouter(r)
	r.Stream().GET("/export", web.NoStore, func(c *web.Ctx) (web.Result, error) {
		return ServeXLSXSheets(c, "test", "multi", cols, sheets)
	})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/export", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d", rec.Code)
	}
	f, err := excelize.OpenReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("OpenReader failed: %v", err)
	}
	defer func() { _ = f.Close() }()
	names := f.GetSheetList()
	if len(names) != 3 || names[0] != "主仓" || names[1] == names[2] {
		t.Fatalf("多工作表名或去重异常: %v", names)
	}
}
