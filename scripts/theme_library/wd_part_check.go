//go:build ignore

// 只校验原生构建器文档，不导入站点或连接业务数据库。
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"

	_ "go_wp/internal/builder/extensions"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/storage/upload"
)

type result struct {
	Status         string `json:"status"`
	Method         string `json:"method"`
	DocumentSHA256 string `json:"documentSHA256"`
	RootCount      int    `json:"rootCount"`
}

func check(path string) (out result, err error) {
	info, err := os.Stat(path)
	if err != nil {
		return out, err
	}
	if !info.Mode().IsRegular() || info.Size() > 32<<20 {
		return out, fmt.Errorf("原生文档不是普通文件或超过32MiB")
	}
	dir, err := os.MkdirTemp("", "wd-part-check-")
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	if err = upload.Init(upload.Config{DefaultProvider: "local", LocalDir: dir, BaseURL: "https://media.example.test"}); err != nil {
		return out, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return out, err
	}
	page, err := builder.ParsePage(raw)
	if err != nil {
		return out, err
	}
	if len(page.Root) == 0 {
		return out, fmt.Errorf("空部件不能作为预设")
	}
	if err = builder.ValidatePage(page); err != nil {
		return out, err
	}
	sum := sha256.Sum256(raw)
	return result{Status: "passed", Method: "builder.ValidatePage", DocumentSHA256: hex.EncodeToString(sum[:]), RootCount: len(page.Root)}, nil
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "用法：wd_part_check <原生document.json>")
		os.Exit(2)
	}
	out, err := check(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if _, err = os.Stdout.Write(append(raw, '\n')); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
