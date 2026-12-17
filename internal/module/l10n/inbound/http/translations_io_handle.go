package l10nhttp

import (
	"strings"

	l10nenums "go_wp/internal/module/l10n/enums"
	json "go_wp/pkg/jsonx"
)

type importPair struct {
	Path string
	Text string
}

type importPayload struct {
	Slots []struct {
		Path string `json:"path"`
		Text string `json:"text"`
	} `json:"slots"`
}

// parseImport 解析导入载荷：json 走结构，csv 只认两列 slot_path,text。
func parseImport(format, payload string) ([]importPair, error) {
	if strings.TrimSpace(payload) == "" {
		return nil, l10nenums.Err(l10nenums.ErrImpEmpty)
	}
	if strings.EqualFold(format, "csv") {
		return parseImportCSV(payload)
	}
	var decoded importPayload
	if err := json.Unmarshal([]byte(payload), &decoded); err != nil {
		return nil, l10nenums.Err(l10nenums.ErrImportFail)
	}
	out := make([]importPair, 0, len(decoded.Slots))
	for _, slot := range decoded.Slots {
		path := strings.TrimSpace(slot.Path)
		if path == "" {
			return nil, l10nenums.Err(l10nenums.ErrSlotEmpty)
		}
		out = append(out, importPair{Path: path, Text: slot.Text})
	}
	if len(out) == 0 {
		return nil, l10nenums.Err(l10nenums.ErrImpNoSlot)
	}
	return out, nil
}

// parseImportCSV 按 RFC4180 读取两列记录：单元格内的引号、逗号与换行都是内容，
// 不按物理行切分（否则多行文案会被拆成两条互不相关的槽位）。
func parseImportCSV(payload string) ([]importPair, error) {
	records, err := readCSVRecords(payload)
	if err != nil {
		return nil, err
	}
	out := make([]importPair, 0, len(records))
	for i, rec := range records {
		if i == 0 && strings.EqualFold(strings.TrimSpace(rec[0]), "slot_path") {
			continue
		}
		path := strings.TrimSpace(rec[0])
		if path == "" {
			return nil, l10nenums.Err(l10nenums.ErrCsvSlot)
		}
		out = append(out, importPair{Path: path, Text: rec[1]})
	}
	if len(out) == 0 {
		return nil, l10nenums.Err(l10nenums.ErrImpNoSlot)
	}
	return out, nil
}

// readCSVRecords 解析整段 CSV：返回每行的两列，未闭合引号视为格式错误。
func readCSVRecords(payload string) ([][2]string, error) {
	var (
		records [][2]string
		fields  []string
		buf     strings.Builder
		inQuote bool
	)
	endField := func() { fields = append(fields, buf.String()); buf.Reset() }
	endRecord := func() error {
		endField()
		if len(fields) != 2 {
			return l10nenums.Err(l10nenums.ErrCsvRow)
		}
		if strings.TrimSpace(fields[0]) != "" || strings.TrimSpace(fields[1]) != "" {
			records = append(records, [2]string{fields[0], fields[1]})
		}
		fields = fields[:0]
		return nil
	}
	for i := 0; i < len(payload); i++ {
		ch := payload[i]
		switch {
		case ch == '"':
			if inQuote && i+1 < len(payload) && payload[i+1] == '"' {
				buf.WriteByte('"')
				i++
				continue
			}
			inQuote = !inQuote
		case ch == ',' && !inQuote:
			endField()
		case (ch == 10 || ch == 13) && !inQuote:
			if ch == 13 && i+1 < len(payload) && payload[i+1] == 10 {
				i++
			}
			if err := endRecord(); err != nil {
				return nil, err
			}
		default:
			buf.WriteByte(ch)
		}
	}
	if inQuote {
		return nil, l10nenums.Err(l10nenums.ErrCsvQuote)
	}
	if buf.Len() > 0 || len(fields) > 0 {
		if err := endRecord(); err != nil {
			return nil, err
		}
	}
	return records, nil
}
