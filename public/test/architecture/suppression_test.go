package architecture

import (
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go_wp/public/test/architecture/internal/source"
)

var suppressionDirective = regexp.MustCompile(`(?i)^\s*(?:[/\*]+\s*)*(nolint\b|lint:(?:file-)?ignore\b|#nosec\b|@ts-(?:ignore|nocheck|expect-error)\b|eslint-disable(?:-next-line|-line)?\b|js-base-skip\b)`)

func scanSuppressions(t *testing.T, path string, body []byte, report func(int, string)) {
	t.Helper()
	check := func(first int, text string) {
		for i, line := range strings.Split(text, "\n") {
			if m := suppressionDirective.FindStringSubmatch(line); m != nil {
				report(first+i, m[1])
			}
		}
	}
	if filepath.Ext(path) != ".go" {
		if _, err := source.TSCode(string(body), check); err != nil {
			t.Errorf("%s 解析失败: %v", path, err)
		}
		return
	}
	file := token.NewFileSet().AddFile(path, -1, len(body))
	var s scanner.Scanner
	s.Init(file, body, func(pos token.Position, msg string) { t.Errorf("%s: %s", pos, msg) }, scanner.ScanComments)
	for {
		pos, tok, text := s.Scan()
		if tok == token.EOF {
			return
		}
		if tok == token.COMMENT {
			check(file.Line(pos), text)
		}
	}
}

func TestNoSuppressionComments(t *testing.T) {
	root := repoRoot(t)
	err := fs.WalkDir(os.DirFS(root), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", "third_party", "vendor":
				return fs.SkipDir
			}
			return nil
		}
		switch filepath.Ext(path) {
		case ".go", ".ts", ".tsx", ".mts", ".cts":
			body, err := os.ReadFile(filepath.Join(root, path))
			if err != nil {
				return err
			}
			scanSuppressions(t, path, body, func(line int, name string) { t.Errorf("%s:%d 禁止注释压制检查 %s", path, line, name) })
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSuppressionCommentSamples(t *testing.T) {
	for _, tc := range []struct{ file, src, want string }{
		{"sample.go", "package p\nvar x = `// @ts-expect-error`\n//nolint:errcheck // 原因\n/*lint:file-ignore X */", "nolint lint:file-ignore"},
		{"sample.ts", "// @ts-nocheck\n/* @ts-ignore */\n// @ts-expect-error\nx(); // eslint-disable-line x\n/*\n * eslint-disable */", "@ts-nocheck @ts-ignore @ts-expect-error eslint-disable-line eslint-disable"},
		{"sample.ts", "const s = '// @ts-ignore'; const t = `\n// @ts-nocheck\n`; const r = /[//]/;", ""},
	} {
		var got []string
		scanSuppressions(t, tc.file, []byte(tc.src), func(_ int, name string) { got = append(got, name) })
		if strings.Join(got, " ") != tc.want {
			t.Errorf("%s: %v, 期望 %q", tc.file, got, tc.want)
		}
	}
}
