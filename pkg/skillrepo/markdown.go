package skillrepo

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"go_wp/pkg/httpclient"
	json "go_wp/pkg/jsonx"
)

const (
	MaxMarkdownBytes = 96 << 10
	maxTree          = 2 << 20
	maxDocuments     = 30
)

type MarkdownFile struct{ Path, URL string }

type MarkdownSource struct {
	File      string
	Text      string
	Files     []MarkdownFile
	Truncated bool
}

// ReadMarkdown 只读取公开 GitHub 的 Markdown 文档或仓库树。目录返回使用原引用的候选链接，不递归请求文件。
func ReadMarkdown(ctx context.Context, raw string) (*MarkdownSource, error) {
	src, blob, err := parseGitHubSource(raw)
	if err != nil {
		return nil, err
	}
	if blob {
		if !strings.EqualFold(path.Ext(src.Path), ".md") {
			return nil, ErrInvalid
		}
		body, err := readPublicGitHub(ctx, "https://raw.githubusercontent.com/"+src.Repository+"/"+src.Ref+"/"+src.Path, MaxMarkdownBytes)
		if err != nil {
			return nil, err
		}
		if len(body) == 0 || !utf8.Valid(body) || slices.Contains(body, byte(0)) {
			return nil, ErrInvalid
		}
		return &MarkdownSource{File: src.Path, Text: string(body)}, nil
	}
	data, err := readPublicGitHub(ctx, "https://api.github.com/repos/"+src.Repository+"/git/trees/"+src.Ref+"?recursive=1", maxTree)
	if err != nil {
		return nil, err
	}
	return markdownFiles(src, data)
}

func readPublicGitHub(ctx context.Context, address string, maxSize int64) (body []byte, err error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	client := httpclient.New(httpclient.Config{MaxRedirects: -1, MaxBodyBytes: maxSize, Timeout: 14 * time.Second})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(ctx, req)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := res.Body.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()
	if res.StatusCode != http.StatusOK {
		return nil, errors.New("GitHub 拉取公开文档失败")
	}
	if res.ContentLength > maxSize {
		return nil, ErrLimit
	}
	body, err = io.ReadAll(io.LimitReader(res.Body, maxSize+1))
	if int64(len(body)) > maxSize || errors.Is(err, httpclient.ErrBodyTooLarge) {
		return nil, ErrLimit
	}
	return body, err
}

func markdownFiles(src Source, data []byte) (*MarkdownSource, error) {
	var tree struct {
		SHA       string `json:"sha"`
		Truncated bool   `json:"truncated"`
		Tree      []struct {
			Path string `json:"path"`
			Type string `json:"type"`
			Mode string `json:"mode"`
			Size int64  `json:"size"`
		} `json:"tree"`
	}
	if err := json.Unmarshal(data, &tree); err != nil || !sha.MatchString(tree.SHA) {
		return nil, ErrInvalid
	}
	out := &MarkdownSource{Truncated: tree.Truncated}
	var other []MarkdownFile
	for _, item := range tree.Tree {
		if item.Type != "blob" || item.Mode != "100644" && item.Mode != "100755" || item.Size <= 0 || item.Size > MaxMarkdownBytes ||
			src.Path != "" && !strings.HasPrefix(item.Path, src.Path+"/") || !strings.EqualFold(path.Ext(item.Path), ".md") {
			continue
		}
		switch strings.ToLower(path.Base(item.Path)) {
		case "readme.md", "changelog.md", "license.md", "contributing.md", "code_of_conduct.md", "security.md":
			continue
		}
		link := "https://github.com/" + src.Repository + "/blob/" + src.Ref + "/" + item.Path
		if _, blob, err := parseGitHubSource(link); err != nil || !blob {
			continue
		}
		entry := MarkdownFile{Path: item.Path, URL: link}
		name := strings.ToLower(item.Path)
		if strings.Contains(name, "agent") || strings.Contains(name, "expert") || strings.HasPrefix(name, "categories/") || strings.HasPrefix(name, "security/") {
			out.Files = append(out.Files, entry)
		} else {
			other = append(other, entry)
		}
	}
	out.Files = append(out.Files, other...)
	if len(out.Files) == 0 {
		return nil, ErrInvalid
	}
	if len(out.Files) > maxDocuments {
		out.Truncated = true
		out.Files = out.Files[:maxDocuments]
	}
	return out, nil
}
