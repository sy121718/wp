package aiservice

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
	aidto "go_wp/internal/module/ai/dto"
)

func TestWorkbenchDocuments(t *testing.T) {
	for _, tc := range []struct{ format, text string }{{"docx", "产品 <说明> & 手册\n只读测试"}, {"xlsx", "标题,售价\n=1+1,10\n测试,3"}} {
		doc, err := new(Service).ExportFile(&aidto.WorkbenchFileExportReq{Format: tc.format, Text: tc.text})
		if err != nil {
			t.Fatal(err)
		}
		extracted, e := extractDocument(context.Background(), "report."+tc.format, doc.Content)
		if e != nil || strings.TrimSpace(extracted.Text) != tc.text {
			t.Fatalf("%s %v %+v", tc.format, e, extracted)
		}
		if tc.format == "xlsx" {
			f, e := excelize.OpenReader(bytes.NewReader(doc.Content))
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			if formula, err := f.GetCellFormula("Sheet1", "A2"); err != nil || formula != "" {
				t.Fatal("以公式写入了不可信单元格")
			}
			if err = f.SetCellFormula("Sheet1", "A2", "1+1"); err != nil {
				t.Fatal(err)
			}
			raw, err := f.WriteToBuffer()
			if err != nil {
				t.Fatal(err)
			}
			if _, e = extractDocument(context.Background(), "data.xlsx", raw.Bytes()); e == nil {
				t.Fatal("接受了公式表格")
			}
		}
	}
	for _, name := range []string{"bad.pdf", "bad.docx", "bad.xlsx", "bad.bin", "../bad.docx"} {
		if _, e := extractDocument(context.Background(), name, []byte("bad")); e == nil {
			t.Fatal(name)
		}
	}
}

func TestWorkbenchPDFText(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("本机未安装 pdftotext")
	}
	if _, err := exec.LookPath("prlimit"); err != nil {
		t.Skip("本机未安装 prlimit")
	}
	const stream = "BT /F1 12 Tf 20 40 Td (Isolated PDF sample) Tj ET"
	var doc bytes.Buffer
	doc.WriteString("%PDF-1.4\n")
	offsets := []int{}
	for i, object := range []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Count 1 /Kids [3 0 R] >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 100] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream),
	} {
		offsets = append(offsets, doc.Len())
		fmt.Fprintf(&doc, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := doc.Len()
	doc.WriteString("xref\n0 6\n0000000000 65535 f \n")
	for _, pos := range offsets {
		fmt.Fprintf(&doc, "%010d 00000 n \n", pos)
	}
	fmt.Fprintf(&doc, "trailer\n<< /Root 1 0 R /Size 6 >>\nstartxref\n%d\n%%%%EOF\n", xref)
	extracted, err := extractDocument(context.Background(), "sample.pdf", doc.Bytes())
	if err != nil || strings.TrimSpace(extracted.Text) != "Isolated PDF sample" {
		t.Fatalf("PDF 提取失败 %+v %v", extracted, err)
	}
	if _, err = extractDocument(context.Background(), "empty.pdf", []byte("%PDF-1.4")); err == nil {
		t.Fatal("无文字错误接受")
	}
	t.Setenv("PATH", "")
	if _, err = extractDocument(context.Background(), "sample.pdf", doc.Bytes()); err == nil || err.Error() != "aiPDFParser" {
		t.Fatal("没有解析器时未给出明确错误", err)
	}
}

func TestWorkbenchWordTable(t *testing.T) {
	const content = "到货清单\n\n型号\t数量\nQ17\t36\nK29\t82\n\n总数：118\n\n仓库\t备注\n北区\t<样本>&"
	doc, err := new(Service).ExportFile(&aidto.WorkbenchFileExportReq{Format: "docx", Text: content})
	if err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(doc.Content), int64(len(doc.Content)))
	if err != nil {
		t.Fatal(err)
	}
	file, err := archive.Open("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		t.Fatal(err)
	}
	markup := string(data)
	if strings.Count(markup, "<w:tbl>") != 2 || strings.Count(markup, "<w:tr>") != 5 || strings.Count(markup, "<w:tc>") != 10 || !strings.Contains(markup, "&lt;样本&gt;&amp;") || strings.Contains(markup, "Q1736") {
		t.Fatal("Word 表格未分列或未转义")
	}
	if strings.Index(markup, "到货清单") > strings.Index(markup, "<w:tbl>") || strings.Index(markup, "总数：118") < strings.Index(markup, "</w:tbl>") || strings.Index(markup, "总数：118") > strings.LastIndex(markup, "<w:tbl>") {
		t.Fatal("正文和表格顺序变化")
	}
	extracted, err := extractDocument(context.Background(), "report.docx", doc.Content)
	if err != nil || strings.TrimSpace(extracted.Text) != content {
		t.Fatalf("表格重读失败 %+v %v", extracted, err)
	}
}
