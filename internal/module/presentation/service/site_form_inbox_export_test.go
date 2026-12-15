package presentationservice

import (
	"bytes"
	"encoding/csv"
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

	raw := formInboxCSV([]presentationcontract.SiteFormReceipt{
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
