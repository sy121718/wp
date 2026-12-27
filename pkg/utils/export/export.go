// Package export 提供后台列表通用的流式导出能力（Excel .xlsx 与 JSON .json）。
//
// 设计原则：
//   - 外壳与写入器 100% 通用：各业务模块只声明白名单 Column[T] 并复用既有筛选查询；
//   - 安全默认：Excel 文本做公式注入防护、数字与时间保留真实单元格类型、图片只导 URL 字符串；
//   - 同步导出设硬上限 MaxRows，响应头统一附带 no-store 与 nosniff。
package export

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	"go_wp/pkg/web"

	"github.com/xuri/excelize/v2"
)

const (
	FormatXLSX = "xlsx"
	FormatJSON = "json"
	FormatCSV  = "csv"

	// MaxRows 限制单次同步导出的最大行数，防止超大查询打满内存或拖垮请求线程。
	MaxRows = 10000

	maxSheetNameRunes = 31
	maxColumnWidth    = 60.0
	minColumnWidth    = 10.0
)

var (
	ErrUnsupportedFormat = facing.WithStatus(errors.New("unsupported export format"), http.StatusBadRequest)
	ErrEmptyFields       = facing.WithStatus(errors.New("no valid export fields selected"), http.StatusBadRequest)
	ErrTooManyRows       = facing.WithStatus(errors.New("export exceeds maximum row limit"), http.StatusBadRequest)
)

// Column 定义单个可导出列：Key 用于 JSON 键与字段勾选参数，Label 用于 Excel 表头与弹窗文案。
type Column[T any] struct {
	Key     string
	Label   string
	Extract func(T) any
}

// Sheet 定义多工作表 Excel 导出中的单个工作表名称与行数据。
type Sheet[T any] struct {
	Name string
	Rows []T
}

// ParseFormat 校验并归一导出格式；空值默认返回 xlsx。
func ParseFormat(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", FormatXLSX, "excel":
		return FormatXLSX, nil
	case FormatJSON:
		return FormatJSON, nil
	case FormatCSV:
		return FormatCSV, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrUnsupportedFormat, raw)
	}
}

// ResolveColumns 按用户提交的字段列表（支持逗号分隔或重复参数）过滤并重排白名单列。
// 未传入任何字段参数时默认返回全部白名单列；传入了非空参数但没有任何有效匹配时报错。
func ResolveColumns[T any](allowed []Column[T], specs []string) ([]Column[T], error) {
	if len(allowed) == 0 {
		return nil, ErrEmptyFields
	}
	tokens := make([]string, 0, len(specs))
	for _, spec := range specs {
		for _, part := range strings.Split(spec, ",") {
			if k := strings.TrimSpace(part); k != "" {
				tokens = append(tokens, k)
			}
		}
	}
	if len(tokens) == 0 {
		out := make([]Column[T], len(allowed))
		copy(out, allowed)
		return out, nil
	}
	byKey := make(map[string]Column[T], len(allowed))
	for _, c := range allowed {
		byKey[c.Key] = c
	}
	seen := make(map[string]struct{}, len(tokens))
	out := make([]Column[T], 0, len(tokens))
	for _, k := range tokens {
		if _, dup := seen[k]; dup {
			continue
		}
		col, ok := byKey[k]
		if !ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, col)
	}
	if len(out) == 0 {
		return nil, ErrEmptyFields
	}
	return out, nil
}

// SanitizeCell 对 Excel 字符串做公式注入防护：若首字符可触发公式求值，前置单引号转成纯文本。
func SanitizeCell(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	default:
		return s
	}
}

// SafeFilename 生成安全下载文件名，去除路径分隔符、引号与控制字符。
func SafeFilename(base, format string) string {
	cleaned := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '"' || r == '\\' || r == '/' || r == ':' || r == '*' || r == '?' || r == '<' || r == '>' || r == '|' {
			return '_'
		}
		return r
	}, strings.TrimSpace(base))
	if cleaned == "" {
		cleaned = "export"
	}
	ext := extOf(format)
	if !strings.HasSuffix(strings.ToLower(cleaned), ext) {
		cleaned += ext
	}
	return cleaned
}

// SetDownloadHeaders 设置统一的文件下载响应头（含 RFC 5987 UTF-8 文件名、no-store 与 nosniff）。
func SetDownloadHeaders(w http.ResponseWriter, baseName, format string) {
	filename := SafeFilename(baseName, format)
	contentType := "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	switch format {
	case FormatJSON:
		contentType = "application/json; charset=utf-8"
	case FormatCSV:
		contentType = "text/csv; charset=utf-8"
	}
	asciiFallback := strings.Map(func(r rune) rune {
		if r >= 0x20 && r <= 0x7e && r != '"' && r != '\\' {
			return r
		}
		return '_'
	}, filename)
	if strings.Trim(asciiFallback, "._") == "" {
		asciiFallback = "export" + extOf(format)
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, asciiFallback, url.PathEscape(filename)))
	web.SetNoStore(w.Header())
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

// ClearDownloadHeaders 在尚未写出文件、需要转交公共错误出口时清除下载专属头。
// 缓存限制和 nosniff 仍适用于错误响应。
func ClearDownloadHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Del("Content-Type")
	h.Del("Content-Disposition")
}

// Serve 统一写出表格导出响应；尚未写正文前失败自动清理下载头并转交错误出口，
// 已写出正文后失败只记日志并返回 response.ErrHandled。
func Serve[T any](c *web.Ctx, scene, baseName, sheetName, format string, cols []Column[T], rows []T) (web.Result, error) {
	w := c.Writer()
	SetDownloadHeaders(w, baseName, format)
	var err error
	switch format {
	case FormatJSON:
		err = WriteJSON(w, cols, rows)
	case FormatCSV:
		err = WriteCSV(w, cols, rows)
	default:
		err = WriteXLSX(w, sheetName, cols, rows)
	}
	if err != nil {
		if !c.Written() {
			ClearDownloadHeaders(w)
			return nil, err
		}
		logger.Scene(scene).Error(err, "导出响应写入失败")
		return nil, response.ErrHandled
	}
	return nil, response.ErrHandled
}

// ServeXLSXSheets 统一写出多工作表 Excel 导出响应；尚未写正文前失败自动清理下载头并转交错误出口，
// 已写出正文后失败只记日志并返回 response.ErrHandled。
func ServeXLSXSheets[T any](c *web.Ctx, scene, baseName string, cols []Column[T], sheets []Sheet[T]) (web.Result, error) {
	w := c.Writer()
	SetDownloadHeaders(w, baseName, FormatXLSX)
	if err := WriteXLSXSheets(w, cols, sheets); err != nil {
		if !c.Written() {
			ClearDownloadHeaders(w)
			return nil, err
		}
		logger.Scene(scene).Error(err, "多工作表导出响应写入失败")
		return nil, response.ErrHandled
	}
	return nil, response.ErrHandled
}

func extOf(format string) string {
	switch format {
	case FormatJSON:
		return ".json"
	case FormatCSV:
		return ".csv"
	default:
		return ".xlsx"
	}
}

// WriteXLSX 以流式 StreamWriter 写出单工作表 Excel .xlsx 文件。
func WriteXLSX[T any](w io.Writer, sheetName string, cols []Column[T], rows []T) error {
	return WriteXLSXSheets(w, cols, []Sheet[T]{{Name: sheetName, Rows: rows}})
}

// WriteXLSXSheets 以流式 StreamWriter 写出多工作表 Excel .xlsx 文件。
func WriteXLSXSheets[T any](w io.Writer, cols []Column[T], sheets []Sheet[T]) error {
	if len(cols) == 0 {
		return ErrEmptyFields
	}
	totalRows := 0
	for _, s := range sheets {
		totalRows += len(s.Rows)
	}
	if totalRows > MaxRows {
		return fmt.Errorf("%w: %d > %d", ErrTooManyRows, totalRows, MaxRows)
	}
	if len(sheets) == 0 {
		sheets = []Sheet[T]{{Name: "Sheet1"}}
	}

	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	headerStyle, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "#19191B"},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"#F4F5F6"}, Pattern: 1},
		Alignment: &excelize.Alignment{
			Vertical: "center",
		},
		Border: []excelize.Border{
			{Type: "bottom", Color: "#D4D4D8", Style: 1},
		},
	})
	if err != nil {
		return err
	}

	usedNames := make(map[string]struct{}, len(sheets))
	defaultSheet := f.GetSheetName(0)
	for idx, s := range sheets {
		sheet := uniqueSheetName(s.Name, usedNames)
		if idx == 0 {
			if defaultSheet != sheet {
				if err := f.SetSheetName(defaultSheet, sheet); err != nil {
					return err
				}
			}
		} else {
			if _, err := f.NewSheet(sheet); err != nil {
				return err
			}
		}
		if err := writeXLSXSheet(f, sheet, headerStyle, cols, s.Rows); err != nil {
			return err
		}
	}
	_, err = f.WriteTo(w)
	return err
}

func writeXLSXSheet[T any](f *excelize.File, sheet string, headerStyle int, cols []Column[T], rows []T) error {
	sw, err := f.NewStreamWriter(sheet)
	if err != nil {
		return err
	}

	// StreamWriter 要求 SetColWidth 必须在首次 SetRow 之前调用，故先按内容估算列宽。
	widths := make([]float64, len(cols))
	header := make([]any, len(cols))
	for i, c := range cols {
		label := c.Label
		if label == "" {
			label = c.Key
		}
		header[i] = excelize.Cell{StyleID: headerStyle, Value: SanitizeCell(label)}
		widths[i] = clampWidth(approxDisplayWidth(label) + 4)
	}
	normRows := make([][]any, len(rows))
	for rIdx, row := range rows {
		vals := make([]any, len(cols))
		for cIdx, c := range cols {
			var raw any
			if c.Extract != nil {
				raw = c.Extract(row)
			}
			v := normalizeXLSXValue(raw)
			vals[cIdx] = v
			if w := approxDisplayWidth(fmt.Sprint(v)) + 2; w > widths[cIdx] {
				widths[cIdx] = clampWidth(w)
			}
		}
		normRows[rIdx] = vals
	}
	for i, width := range widths {
		if err := sw.SetColWidth(i+1, i+1, width); err != nil {
			return err
		}
	}
	if err := sw.SetRow("A1", header, excelize.RowOpts{Height: 24}); err != nil {
		return err
	}
	for rIdx, vals := range normRows {
		cell, cerr := excelize.CoordinatesToCellName(1, rIdx+2)
		if cerr != nil {
			return cerr
		}
		if err := sw.SetRow(cell, vals); err != nil {
			return err
		}
	}
	if err := sw.Flush(); err != nil {
		return err
	}
	_ = f.SetPanes(sheet, &excelize.Panes{
		Freeze:      true,
		YSplit:      1,
		TopLeftCell: "A2",
		ActivePane:  "bottomLeft",
	})
	return nil
}

// WriteJSON 以流式 JSON 数组格式写出导出数据，对象键为 Column.Key。
func WriteJSON[T any](w io.Writer, cols []Column[T], rows []T) error {
	if len(cols) == 0 {
		return ErrEmptyFields
	}
	if len(rows) > MaxRows {
		return fmt.Errorf("%w: %d > %d", ErrTooManyRows, len(rows), MaxRows)
	}
	if _, err := io.WriteString(w, "[\n"); err != nil {
		return err
	}
	for i, row := range rows {
		if i > 0 {
			if _, err := io.WriteString(w, ",\n"); err != nil {
				return err
			}
		}
		obj := make(map[string]any, len(cols))
		for _, c := range cols {
			if c.Extract != nil {
				obj[c.Key] = c.Extract(row)
			} else {
				obj[c.Key] = nil
			}
		}
		if err := json.MarshalWrite(w, obj); err != nil {
			return err
		}
		if _, err := io.WriteString(w, "\n"); err != nil {
			return err
		}
	}
	_, err := io.WriteString(w, "]\n")
	return err
}

// WriteCSV 以带 UTF-8 BOM 的 CSV 格式写出导出数据（带单元格公式注入防护）。
func WriteCSV[T any](w io.Writer, cols []Column[T], rows []T) error {
	if len(cols) == 0 {
		return ErrEmptyFields
	}
	if len(rows) > MaxRows {
		return fmt.Errorf("%w: %d > %d", ErrTooManyRows, len(rows), MaxRows)
	}
	if _, err := io.WriteString(w, "\xef\xbb\xbf"); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	header := make([]string, len(cols))
	for i, c := range cols {
		if c.Label != "" {
			header[i] = SanitizeCell(c.Label)
		} else {
			header[i] = SanitizeCell(c.Key)
		}
	}
	if err := cw.Write(header); err != nil {
		return err
	}
	record := make([]string, len(cols))
	for _, row := range rows {
		for i, c := range cols {
			var raw any
			if c.Extract != nil {
				raw = c.Extract(row)
			}
			v := normalizeXLSXValue(raw)
			if v == "" {
				record[i] = ""
			} else if t, ok := v.(time.Time); ok {
				record[i] = t.Format(time.RFC3339)
			} else {
				record[i] = fmt.Sprint(v)
			}
		}
		if err := cw.Write(record); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func normalizeXLSXValue(raw any) any {
	switch v := raw.(type) {
	case nil:
		return ""
	case string:
		return SanitizeCell(v)
	case []string:
		return SanitizeCell(strings.Join(v, ", "))
	case bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return v
	case time.Time:
		if v.IsZero() {
			return ""
		}
		return v
	case *time.Time:
		if v == nil || v.IsZero() {
			return ""
		}
		return *v
	default:
		return SanitizeCell(fmt.Sprint(v))
	}
}

func uniqueSheetName(raw string, used map[string]struct{}) string {
	base := sanitizeSheetName(raw)
	candidate := base
	for seq := 2; ; seq++ {
		key := strings.ToLower(candidate)
		if _, exists := used[key]; !exists {
			used[key] = struct{}{}
			return candidate
		}
		suffix := "_" + strconv.Itoa(seq)
		candidate = truncateRunes(base, maxSheetNameRunes-utf8.RuneCountInString(suffix)) + suffix
	}
}

func truncateRunes(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

func sanitizeSheetName(name string) string {
	cleaned := strings.Map(func(r rune) rune {
		switch r {
		case '\\', '/', '?', '*', '[', ']', ':':
			return ' '
		default:
			return r
		}
	}, strings.TrimSpace(name))
	if cleaned == "" {
		return "Sheet1"
	}
	return truncateRunes(cleaned, maxSheetNameRunes)
}

func approxDisplayWidth(s string) float64 {
	var w float64
	for _, r := range s {
		if r > 0x7f {
			w += 1.9
		} else {
			w += 1.0
		}
	}
	return w
}

func clampWidth(w float64) float64 {
	if w < minColumnWidth {
		return minColumnWidth
	}
	if w > maxColumnWidth {
		return maxColumnWidth
	}
	return w
}
