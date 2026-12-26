package aiservice

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
)

const (
	maxUpload  = 4 << 20
	maxExtract = 64 << 10
	maxRows    = 1000
	maxColumns = 64
)

var documentSlots = make(chan struct{}, 4)

func documentTooLarge() error {
	return facing.WithStatus(facing.New(enums.ErrRequestEntityTooLarge), http.StatusRequestEntityTooLarge)
}

// ImportFile 只接受单个上传，不保留文件，不执行任何文档中的脚本、链接或公式。
func (s *Service) ImportFile(ctx context.Context, req *aidto.WorkbenchFileImportReq) (*aidto.WorkbenchFileImportResp, error) {
	if req == nil || len(req.Files) != 1 || req.Files[0] == nil {
		return nil, ErrInvalidParam
	}
	file := req.Files[0]
	if file.Size > maxUpload {
		return nil, documentTooLarge()
	}
	select {
	case documentSlots <- struct{}{}:
		defer func() { <-documentSlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	f, err := file.Open()
	if err != nil {
		return nil, ErrInvalidParam
	}
	data, readErr := io.ReadAll(io.LimitReader(f, maxUpload+1))
	if errors.Join(readErr, f.Close()) != nil {
		return nil, ErrInvalidParam
	}
	return extractDocument(ctx, file.Filename, data)
}

func extractDocument(ctx context.Context, name string, data []byte) (*aidto.WorkbenchFileImportResp, error) {
	if len(data) > maxUpload {
		return nil, documentTooLarge()
	}
	if len(data) == 0 || len(name) > 250 || strings.ContainsAny(name, "/\\\r\n\x00") || !utf8.ValidString(name) {
		return nil, ErrInvalidParam
	}
	var text string
	var err error
	switch strings.ToLower(path.Ext(name)) {
	case ".pdf":
		text, err = extractPDF(ctx, data)
	case ".docx", ".xlsx":
		word := strings.EqualFold(path.Ext(name), ".docx")
		text, err = extractOffice(data, word)
		if !word {
			name = strings.TrimSuffix(name, path.Ext(name)) + ".csv"
		}
	default:
		return nil, ErrInvalidParam
	}
	if err != nil {
		return nil, err
	}
	if len(text) > maxExtract {
		return nil, documentTooLarge()
	}
	if strings.TrimSpace(text) == "" || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return nil, ErrInvalidParam
	}
	return &aidto.WorkbenchFileImportResp{Name: name, Text: text}, nil
}

func extractPDF(ctx context.Context, data []byte) (string, error) {
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return "", ErrInvalidParam
	}
	// 不传入服务器环境，不读用户路径。系统无受限解析能力时明确拒绝，不改用无界进程。
	binary, err := exec.LookPath("pdftotext")
	if err != nil {
		return "", facing.WithStatus(aienums.Err(aienums.ErrPDFParser), http.StatusServiceUnavailable)
	}
	limit, err := exec.LookPath("prlimit")
	if err != nil {
		return "", facing.WithStatus(aienums.Err(aienums.ErrPDFParser), http.StatusServiceUnavailable)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, limit, "--as=268435456", "--cpu=3", "--fsize=0", "--nofile=32", "--", binary, "-enc", "UTF-8", "-nopgbrk", "-", "-")
	cmd.Dir = "/"
	cmd.Env = []string{"LANG=C.UTF-8", "HOME=/nonexistent"}
	cmd.Stdin = bytes.NewReader(data)
	output, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err = cmd.Start(); err != nil {
		return "", facing.WithStatus(aienums.Err(aienums.ErrPDFParser), http.StatusServiceUnavailable)
	}
	contents, readErr := io.ReadAll(io.LimitReader(output, maxExtract+1))
	if len(contents) > maxExtract || readErr != nil {
		cancel()
	}
	waitErr := cmd.Wait()
	if len(contents) > maxExtract {
		return "", documentTooLarge()
	}
	if errors.Join(readErr, waitErr) != nil || len(bytes.TrimSpace(contents)) == 0 {
		return "", facing.WithStatus(aienums.Err(aienums.ErrPDFText), http.StatusUnprocessableEntity)
	}
	return string(contents), nil
}

func extractOffice(data []byte, word bool) (string, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(archive.File) > 256 {
		return "", ErrInvalidParam
	}
	seen := map[string]bool{}
	var total uint64
	var sheetCount int
	var text string
	for _, part := range archive.File {
		name := strings.ToLower(part.Name)
		if seen[name] || strings.Contains(name, "..") || strings.ContainsAny(name, "\\\x00") || strings.HasPrefix(name, "/") || strings.HasSuffix(name, ".bin") || strings.Contains(name, "externallinks/") || part.Flags&1 != 0 {
			return "", ErrInvalidParam
		}
		seen[name] = true
		if part.UncompressedSize64 > 4<<20 {
			return "", documentTooLarge()
		}
		total += part.UncompressedSize64
		if total > 16<<20 {
			return "", documentTooLarge()
		}
		sheet := strings.HasPrefix(name, "xl/worksheets/") && strings.HasSuffix(name, ".xml")
		if sheet {
			sheetCount++
		}
		if !sheet && name != "word/document.xml" {
			continue
		}
		stream, err := part.Open()
		if err != nil {
			return "", ErrInvalidParam
		}
		content, readErr := readOfficeXML(io.LimitReader(stream, 4<<20+1), !sheet)
		if closeErr := stream.Close(); readErr != nil {
			return "", readErr
		} else if closeErr != nil {
			return "", ErrInvalidParam
		}
		if !sheet {
			text = content
		}
	}
	if !seen["[content_types].xml"] || !seen["_rels/.rels"] {
		return "", ErrInvalidParam
	}
	if word {
		if !seen["word/document.xml"] || sheetCount != 0 {
			return "", ErrInvalidParam
		}
		return text, nil
	}
	if sheetCount != 1 || !seen["xl/workbook.xml"] || seen["word/document.xml"] {
		return "", ErrInvalidParam
	}
	return extractWorkbook(data)
}

// 解压前后均有限额。先校验工作表坐标，拒绝极稀疏的伪造行列；Word 只读取正文文字节点。
func readOfficeXML(r io.Reader, word bool) (string, error) {
	d := xml.NewDecoder(r)
	var out strings.Builder
	var stack []string
	var inCell bool
	var rowCells, paragraphs int
	cells := 0
	for {
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", ErrInvalidParam
		}
		switch v := token.(type) {
		case xml.Directive:
			return "", ErrInvalidParam
		case xml.StartElement:
			tag := v.Name.Local
			stack = append(stack, tag)
			if len(stack) > 64 {
				return "", ErrInvalidParam
			}
			if word {
				switch tag {
				case "tr":
					rowCells = 0
				case "tc":
					inCell = true
					paragraphs = 0
					if rowCells > 0 {
						out.WriteByte('\t')
					}
					rowCells++
				case "p":
					if inCell && paragraphs > 0 {
						out.WriteByte(' ')
					}
					paragraphs++
				case "vanish", "del", "instrText":
					return "", ErrInvalidParam
				case "br":
					out.WriteByte('\n')
				case "tab":
					out.WriteByte('\t')
				}
			} else {
				if tag == "f" {
					return "", ErrInvalidParam
				}
				if tag == "c" {
					cells++
					if cells > 10000 {
						return "", documentTooLarge()
					}
				}
				for _, a := range v.Attr {
					if a.Name.Local == "hidden" && (a.Value == "1" || a.Value == "true") {
						return "", ErrInvalidParam
					}
					if a.Name.Local == "r" && tag == "c" {
						col, row, err := excelize.CellNameToCoordinates(a.Value)
						if err != nil || row > maxRows || col > maxColumns {
							return "", ErrInvalidParam
						}
					}
				}
			}
		case xml.EndElement:
			if word && v.Name.Local == "tc" {
				inCell = false
			}
			if word && (v.Name.Local == "tr" || v.Name.Local == "p" && !inCell) {
				out.WriteByte('\n')
			}
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if word && len(stack) > 2 && stack[0] == "document" && stack[1] == "body" && stack[len(stack)-1] == "t" {
				out.Write(v)
			}
		}
		if out.Len() > maxExtract {
			return "", documentTooLarge()
		}
	}
	return out.String(), nil
}

func extractWorkbook(data []byte) (string, error) {
	book, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{UnzipSizeLimit: 16 << 20, UnzipXMLSizeLimit: 4 << 20, RawCellValue: true})
	if err != nil {
		return "", ErrInvalidParam
	}
	defer book.Close()
	sheets := book.GetSheetList()
	if len(sheets) != 1 {
		return "", ErrInvalidParam
	}
	if visible, err := book.GetSheetVisible(sheets[0]); err != nil || !visible {
		return "", ErrInvalidParam
	}
	rows, err := book.Rows(sheets[0])
	if err != nil {
		return "", ErrInvalidParam
	}
	defer rows.Close()
	var output bytes.Buffer
	writer := csv.NewWriter(&output)
	count := 0
	for rows.Next() {
		count++
		if count > maxRows {
			return "", documentTooLarge()
		}
		row, err := rows.Columns(excelize.Options{RawCellValue: true})
		if err != nil || len(row) > maxColumns {
			return "", ErrInvalidParam
		}
		if err := writer.Write(row); err != nil {
			return "", ErrInvalidParam
		}
		writer.Flush()
		if output.Len() > maxExtract {
			return "", documentTooLarge()
		}
	}
	if rows.Error() != nil || writer.Error() != nil {
		return "", ErrInvalidParam
	}
	return output.String(), nil
}

type ExportedDocument struct {
	Content   []byte
	MediaType string
	Name      string
}

func (s *Service) ExportFile(req *aidto.WorkbenchFileExportReq) (*ExportedDocument, error) {
	if req == nil || strings.TrimSpace(req.Text) == "" || strings.ContainsRune(req.Text, 0) || !utf8.ValidString(req.Text) {
		return nil, ErrInvalidParam
	}
	if len(req.Text) > maxExtract {
		return nil, documentTooLarge()
	}
	doc := &ExportedDocument{Name: "report." + req.Format}
	var err error
	switch req.Format {
	case "xlsx":
		doc.MediaType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
		doc.Content, err = writeWorkbook(req.Text)
	case "docx":
		doc.MediaType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
		doc.Content, err = writeDocument(req.Text)
	default:
		return nil, ErrInvalidParam
	}
	if err != nil {
		return nil, err
	}
	return doc, nil
}

// 单元格始终按字符串写入，保留 SKU 前导零，也不解释公式。
func writeWorkbook(text string) ([]byte, error) {
	r := csv.NewReader(strings.NewReader(text))
	book := excelize.NewFile()
	defer book.Close()
	cells := 0
	for row := 1; ; row++ {
		cols, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(cols) > maxColumns || row > maxRows {
			return nil, ErrInvalidParam
		}
		cells += len(cols)
		if cells > 10000 {
			return nil, documentTooLarge()
		}
		for i, value := range cols {
			cell, err := excelize.CoordinatesToCellName(i+1, row)
			if err != nil || utf8.RuneCountInString(value) > 32767 {
				return nil, ErrInvalidParam
			}
			if err := book.SetCellStr("Sheet1", cell, value); err != nil {
				return nil, err
			}
		}
	}
	b, err := book.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func writeParagraph(doc *bytes.Buffer, text string, header bool) error {
	doc.WriteString(`<w:p><w:r>`)
	if header {
		doc.WriteString(`<w:rPr><w:b/></w:rPr>`)
	}
	doc.WriteString(`<w:t xml:space="preserve">`)
	if err := xml.EscapeText(doc, []byte(text)); err != nil {
		return err
	}
	doc.WriteString(`</w:t></w:r></w:p>`)
	return nil
}

// 工作台以换行和制表符保留回答中的表格边界。导出真正的表格，Word 可逐格编辑并跨页重复表头。
func writeWordTable(doc *bytes.Buffer, lines []string, cols int) error {
	if len(lines) > maxRows || cols > maxColumns || cols*len(lines) > 10000 {
		return documentTooLarge()
	}
	width := strconv.Itoa(9000 / cols)
	doc.WriteString(`<w:tbl><w:tblPr><w:tblW w:w="5000" w:type="pct"/><w:tblBorders>`)
	for _, side := range []string{"top", "left", "bottom", "right", "insideH", "insideV"} {
		doc.WriteString(`<w:` + side + ` w:val="single" w:sz="4" w:color="CBD5E1"/>`)
	}
	doc.WriteString(`</w:tblBorders></w:tblPr><w:tblGrid>`)
	for range cols {
		doc.WriteString(`<w:gridCol w:w="` + width + `"/>`)
	}
	doc.WriteString(`</w:tblGrid>`)
	for row, line := range lines {
		doc.WriteString(`<w:tr>`)
		if row == 0 {
			doc.WriteString(`<w:trPr><w:tblHeader/></w:trPr>`)
		}
		for _, cell := range strings.Split(line, "\t") {
			doc.WriteString(`<w:tc><w:tcPr><w:tcW w:w="` + width + `" w:type="dxa"/>`)
			if row == 0 {
				doc.WriteString(`<w:shd w:fill="E8EFF8"/>`)
			}
			doc.WriteString(`</w:tcPr>`)
			if err := writeParagraph(doc, cell, row == 0); err != nil {
				return err
			}
			doc.WriteString(`</w:tc>`)
		}
		doc.WriteString(`</w:tr>`)
	}
	doc.WriteString(`</w:tbl>`)
	return nil
}

func writeDocument(text string) ([]byte, error) {
	var doc bytes.Buffer
	doc.WriteString(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`)
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); {
		cols := strings.Count(lines[i], "\t") + 1
		end := i + 1
		if cols > 1 {
			for end < len(lines) && strings.Count(lines[end], "\t")+1 == cols {
				end++
			}
		}
		if end-i >= 2 {
			if err := writeWordTable(&doc, lines[i:end], cols); err != nil {
				return nil, err
			}
		} else if err := writeParagraph(&doc, lines[i], false); err != nil {
			return nil, err
		}
		if doc.Len() > 4<<20 {
			return nil, documentTooLarge()
		}
		i = end
	}
	doc.WriteString(`</w:body></w:document>`)
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for _, part := range []struct{ name, value string }{
		{"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`},
		{"_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`},
		{"word/document.xml", doc.String()},
	} {
		entry, e := archive.Create(part.name)
		if e != nil {
			return nil, e
		}
		if _, e = io.WriteString(entry, part.value); e != nil {
			return nil, e
		}
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}
