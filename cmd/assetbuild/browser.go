package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const browserArchiveRel = "internal/templates/static/download/go-wp-browser.zip"

// 只分发浏览器运行所需的固定文件。测试、文档、调试样本和临时目录永不入包。
var browserEntries = []string{
	"manifest.json", "worker.js", "bridge.js", "snapshot.js", "target.js", "popup.html", "popup.js", "confirm.html", "confirm.js", "panel.css", "render.js", "renderer.html", "measure.js",
}

func browserFiles(root string) ([]generated, error) {
	out := make([]generated, 0, len(browserEntries))
	for _, name := range browserEntries {
		src := filepath.Join(root, "browser-extension", name)
		if name == "measure.js" {
			src = filepath.Join(root, "pkg/httpclient/reference/measure.js")
		}
		info, err := os.Lstat(src)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("浏览器扩展资源必须为普通文件 %s", src)
		}
		data, err := os.ReadFile(src)
		if err != nil {
			return nil, err
		}
		if name == "measure.js" {
			data = append(data, []byte("\nexport {measure}\n")...)
		}
		out = append(out, generated{rel: name, data: data})
	}
	return out, nil
}

func buildBrowserArchive(root string) (generated, error) {
	files, err := browserFiles(root)
	if err != nil {
		return generated{}, err
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, file := range files {
		header := zip.FileHeader{Name: file.rel, Method: zip.Deflate, Modified: time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)}
		header.SetMode(0644)
		entry, err := w.CreateHeader(&header)
		if err != nil {
			return generated{}, err
		}
		if _, err = entry.Write(file.data); err != nil {
			return generated{}, err
		}
	}
	if err := w.Close(); err != nil {
		return generated{}, err
	}
	return generated{rel: browserArchiveRel, data: buf.Bytes()}, nil
}

func writeBrowserDir(root string) error {
	files, err := browserFiles(root)
	if err != nil {
		return err
	}
	dest := filepath.Join(root, "tmp", "browser-extension")
	if err = os.MkdirAll(dest, 0755); err != nil {
		return err
	}
	for _, file := range files {
		name := filepath.Join(dest, file.rel)
		if info, err := os.Lstat(name); err == nil && !info.Mode().IsRegular() {
			return fmt.Errorf("扩展输出不是普通文件 %s", name)
		}
		if err = os.WriteFile(name, file.data, 0644); err != nil {
			return err
		}
	}
	fmt.Println(dest)
	return nil
}
