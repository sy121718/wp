package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"go_wp/pkg/view/engine"
	"go_wp/pkg/view/jet"
)

// 单文件检查直接展开磁盘原文，不装配应用、不解析外部引用。引擎没有列信息时定位到行首。
func checkNativeFile(path string) error {
	file, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	source, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("%s:1:1: %w", file, err)
	}
	_, err = jet.ExpandAdminSugar(file, string(source))
	if err == nil {
		return nil
	}
	var te *engine.TemplateError
	if errors.As(err, &te) {
		return fmt.Errorf("%s:%d:%d: %w", file, max(1, te.Line), max(1, te.Column), te.Err)
	}
	return fmt.Errorf("%s:1:1: %w", file, err)
}

// 所有模板根都走同一次展开。失败时仍用原文检查 URL，避免遗漏同文件的其他问题。
func checkNativeAndURLs(file, source string) []string {
	expanded, err := jet.ExpandAdminSugar(file, source)
	var issues []string
	if err != nil {
		issues = append(issues, formatParseError(file, err))
		expanded = source
	}
	return append(issues, checkURLAttributes(file, stripJetComments(expanded))...)
}
