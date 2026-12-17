package l10nhttp

import (
	"errors"
	"strings"
	"testing"

	l10ndto "go_wp/internal/module/l10n/dto"
	l10nenums "go_wp/internal/module/l10n/enums"
	"go_wp/pkg/facing"
)

// JSON 与 CSV 两种导入格式必须解出同一批 (槽位, 译文) 对。
func TestParseImportJSONAndCSV(t *testing.T) {
	jsonPayload := `{"slots":[{"path":"settings/seo/title","text":"About"},{"path":"route/slug","text":"about-us"}]}`
	fromJSON, err := parseImport("json", jsonPayload)
	if err != nil {
		t.Fatalf("JSON 导入解析失败：%v", err)
	}
	csvPayload := "slot_path,text\nsettings/seo/title,About\nroute/slug,about-us\n"
	fromCSV, err := parseImport("csv", csvPayload)
	if err != nil {
		t.Fatalf("CSV 导入解析失败：%v", err)
	}
	if len(fromJSON) != len(fromCSV) {
		t.Fatalf("两种格式条数不一致：%d vs %d", len(fromJSON), len(fromCSV))
	}
	for i := range fromJSON {
		if fromJSON[i] != fromCSV[i] {
			t.Fatalf("第 %d 条不一致：%+v vs %+v", i, fromJSON[i], fromCSV[i])
		}
	}
}

// CSV 单元里的引号、逗号与换行必须按 RFC4180 处理，不能被裸分割。
func TestParseImportCSVHandlesQuoting(t *testing.T) {
	payload := "slot_path,text\nroot/hd1/props/text,\"hello, \"\"world\"\"\"\nroot/hd2/props/text,\"line1\nline2\"\n"
	pairs, err := parseImport("csv", payload)
	if err != nil {
		t.Fatalf("CSV 解析失败：%v", err)
	}
	if len(pairs) != 2 {
		t.Fatalf("条数不对：%d", len(pairs))
	}
	if pairs[0].Text != `hello, "world"` {
		t.Fatalf("引号与逗号解析错误：%q", pairs[0].Text)
	}
	if pairs[1].Text != "line1\nline2" {
		t.Fatalf("单元格内换行解析错误：%q", pairs[1].Text)
	}
}

// 空槽位、缺列与非法格式必须报错，且都是带 key + 400 状态的业务错误。
func TestParseImportRejectsBadRows(t *testing.T) {
	cases := []struct {
		name, format, payload string
		wantKey               string
	}{
		{"空槽位", "json", `{"slots":[{"path":"","text":"x"}]}`, l10nenums.ErrSlotEmpty},
		{"缺列", "csv", "only-one-column\n", l10nenums.ErrCsvRow},
		{"未知格式", "yaml", "a,b", l10nenums.ErrImportFail},
		{"空内容", "json", "  ", l10nenums.ErrImpEmpty},
		{"引号未闭合", "csv", "slot_path,text\n\"unclosed,text\n", l10nenums.ErrCsvQuote},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseImport(tc.format, tc.payload)
			if err == nil {
				t.Fatalf("%s 应当报错", tc.name)
			}
			if !errors.Is(err, l10nenums.Err(tc.wantKey)) {
				t.Fatalf("错误 key 应为 %q，实际 %v", tc.wantKey, err)
			}
			if status, ok := facing.StatusOf(err); !ok || status != 400 {
				t.Fatalf("错误状态应为 400，实际 %d (%v)", status, ok)
			}
		})
	}
}

// 导出覆盖全部槽位（空槽位留给外部翻译），CSV 单元格按需加引号。
func TestExportSlotsCoversAllAndQuotesCells(t *testing.T) {
	rows := []l10ndto.EditorRow{
		{Path: "settings/seo/title", Approved: "About, us"},
		{Path: "root/hd1/props/text", Draft: ""},
		{Path: "root/hd2/props/text", Draft: `say "hi"`},
	}
	out := exportSlots(rows)
	if len(out) != 3 {
		t.Fatalf("应当导出全部 3 条，实际 %d", len(out))
	}
	if out[1].Text != "" {
		t.Fatalf("空槽位应导出空译文，实际 %q", out[1].Text)
	}
	if got := csvCell(out[0].Text); got != `"About, us"` {
		t.Fatalf("含逗号单元格引号错误：%s", got)
	}
	if got := csvCell(out[2].Text); got != `"say ""hi"""` {
		t.Fatalf("含引号单元格转义错误：%s", got)
	}
	if strings.Contains(csvCell("plain"), `"`) {
		t.Fatal("普通单元格不应加引号")
	}
}
