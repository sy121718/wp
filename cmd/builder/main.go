package main

import (
	_ "embed"
	"errors"
	json "go_wp/pkg/jsonx"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"go_wp/pkg/logger"

	"go_wp/pkg/web"
)

var (
	pageIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-5][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)
	artifactMu    sync.Mutex
)

const (
	previewArtifactRoot = "public/builder-preview"
	maxGenerateBodySize = 4 << 20
)

type generateRequest struct {
	PageID   string          `json:"pageId"`
	HTML     string          `json:"html"`
	Document json.RawMessage `json:"document"`
}

type documentIdentity struct {
	SchemaVersion int    `json:"schemaVersion"`
	ID            string `json:"id"`
}

func validateGenerateRequest(request generateRequest) error {
	if !pageIDPattern.MatchString(request.PageID) {
		return errors.New("页面 ID 格式无效")
	}
	if !strings.HasPrefix(strings.TrimSpace(request.HTML), "<!DOCTYPE html>") {
		return errors.New("HTML 产物格式无效")
	}
	if !json.Valid(request.Document) {
		return errors.New("Page Document 格式无效")
	}
	var identity documentIdentity
	if err := json.Unmarshal(request.Document, &identity); err != nil {
		return err
	}
	if identity.SchemaVersion != 2 || identity.ID != request.PageID {
		return errors.New("Page Document 与页面 ID 不匹配")
	}
	return nil
}

func writePreviewArtifact(root string, request generateRequest) error {
	if err := validateGenerateRequest(request); err != nil {
		return err
	}
	artifactMu.Lock()
	defer artifactMu.Unlock()

	directory := filepath.Join(root, request.PageID)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	files := []struct {
		name string
		data []byte
	}{
		{name: "index.html", data: []byte(request.HTML)},
		{name: "document.json", data: request.Document},
	}
	for _, file := range files {
		temporary := filepath.Join(directory, "."+file.name+".tmp")
		if err := os.WriteFile(temporary, file.data, 0o644); err != nil {
			return err
		}
		if err := os.Rename(temporary, filepath.Join(directory, file.name)); err != nil {
			_ = os.Remove(temporary)
			return err
		}
	}
	return nil
}

//go:embed preview.html
var previewForm []byte

func previewPage(c *web.Ctx) {
	id := c.QueryValue("id")
	if id == "" {
		c.Bytes(http.StatusOK, "text/html; charset=utf-8", previewForm)
		return
	}
	if !pageIDPattern.MatchString(id) {
		c.String(http.StatusBadRequest, "页面 ID 格式无效")
		return
	}
	c.Redirect(http.StatusFound, "/builder-preview/"+id+"/")
}

func main() {
	router := web.New(nil)
	router.Static("/static", "internal/templates/static")
	if err := os.MkdirAll(previewArtifactRoot, 0o755); err != nil {
		logger.Scene("build").Error(err, "创建测试产物目录失败")
		log.Fatal("创建测试产物目录失败")
	}
	router.Static("/builder-preview", previewArtifactRoot)

	router.POST("/builder/generate", func(c *web.Ctx) {
		c.Request().Body = http.MaxBytesReader(c.Writer(), c.Request().Body, maxGenerateBodySize)
		request, bindErr := c.BindJSON[generateRequest]()
		if bindErr != nil {
			c.JSON(http.StatusBadRequest, map[string]any{"code": 400, "message": "生成请求格式无效"})
			return
		}
		if err := writePreviewArtifact(previewArtifactRoot, *request); err != nil {
			c.JSON(http.StatusBadRequest, map[string]any{"code": 400, "message": err.Error()})
			return
		}
		url := "/builder-preview/" + request.PageID + "/"
		c.JSON(http.StatusOK, map[string]any{"code": 0, "message": "测试 HTML 已生成", "data": map[string]any{"url": url}})
	})

	router.GET("/builder/document", func(c *web.Ctx) {
		pageID := c.QueryValue("id")
		if !pageIDPattern.MatchString(pageID) {
			c.JSON(http.StatusBadRequest, map[string]any{"code": 400, "message": "页面 ID 格式无效"})
			return
		}
		path := filepath.Join(previewArtifactRoot, pageID, "document.json")
		if _, err := os.Stat(path); err != nil {
			if os.IsNotExist(err) {
				c.JSON(http.StatusNotFound, map[string]any{"code": 404, "message": "Page Document 不存在"})
				return
			}
			c.JSON(http.StatusInternalServerError, map[string]any{"code": 500, "message": err.Error()})
			return
		}
		c.File(path)
	})

	router.GET("/builder", previewPage)

	router.GET("/", func(c *web.Ctx) {
		c.Redirect(http.StatusFound, "/builder")
	})

	addr := "127.0.0.1:8080"
	logger.Scene("build").With("addr", addr).Info("构建器启动（仅本机可访问）")
	if err := http.ListenAndServe(addr, router); err != nil {
		logger.Scene("build").Error(err, "构建器启动失败")
		log.Fatal("启动失败")
	}
}
