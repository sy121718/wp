package presentationservice

import (
	"bytes"
	"encoding/csv"
	"strconv"
	"strings"
	"testing"
	"time"

	presentationcontract "go_wp/internal/module/presentation/contract"
)

func TestSafeCSVCellAndFormInboxCSV(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"normal text", "normal text"},
		{"  =1+2", "'  =1+2"},
		{"\nhello", "'\nhello"},
		{"\ufeff＠SUM(1)", "'\ufeff＠SUM(1)"},
		{"　＋101", "'　＋101"},
		{"   中文", "   中文"},
		{"张三", "张三"},
		{"=CMD|' /C calc'!A0", "'=CMD|' /C calc'!A0"},
		{"+1+1", "'+1+1"},
		{"-100", "'-100"},
		{"@SUM(1,2)", "'@SUM(1,2)"},
		{"\tindented", "'\tindented"},
		{"\rcarriage", "'\rcarriage"},
	}
	for _, tc := range cases {
		if got := safeCSVCell(tc.in); got != tc.want {
			t.Fatalf("safeCSVCell(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	raw, err := formInboxCSV([]presentationcontract.SiteFormReceipt{
		{
			CreatedAt: time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC),
			PagePath:  "/contact",
			Instance:  "lead",
			Status:    "unread",
			Fields: map[string]string{
				"name":    "=HYPERLINK(\"http://evil\")",
				"message": "hello",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(raw, []byte("\ufeff")) {
		t.Fatal("exported CSV must start with UTF-8 BOM")
	}
	records, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(raw, []byte("\ufeff")))).ReadAll()
	if err != nil || len(records) != 2 {
		t.Fatalf("failed reading exported CSV: %v rows=%d", err, len(records))
	}
	if !strings.HasPrefix(records[1][5], "'=") {
		t.Fatalf("formula payload was not escaped: %q", records[1][5])
	}
}

func TestFormInboxCSVRejectsSparseWideExports(t *testing.T) {
	rows := make([]presentationcontract.SiteFormReceipt, formInboxExportMaxFields+1)
	for i := range rows {
		rows[i].Fields = map[string]string{"field" + strconv.Itoa(i): "1"}
	}
	if raw, err := formInboxCSV(rows); err == nil || raw != nil {
		t.Fatal("稀疏字段并集超过上限仍导出")
	}
	if _, err := formInboxCSV(rows[:formInboxExportMaxFields]); err != nil {
		t.Fatal(err)
	}
	if raw, err := formInboxCSV([]presentationcontract.SiteFormReceipt{{Fields: map[string]string{"field": strings.Repeat("\"", formInboxExportMaxBytes/2)}}}); err == nil || raw != nil {
		t.Fatal("CSV 转义后超过上限仍导出")
	}
}
