// Package reference 读取用户明确指定的公开资料和参考页面结构。
package reference

import (
	"context"
	"errors"
	"html"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"

	"go_wp/pkg/httpclient"
	json "go_wp/pkg/jsonx"
)

type Article struct {
	Title   string `json:"title"`
	Snippet string `json:"snippet"`
	Source  string `json:"source"`
}

var tags = regexp.MustCompile("<[^>]*>")

func wikipedia(ctx context.Context, client *httpclient.Client, term string) ([]Article, error) {
	u := "https://zh.wikipedia.org/w/api.php?action=query&list=search&format=json&srlimit=5&srsearch=" + url.QueryEscape(term)
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("User-Agent", "go_wp/1.0 (local CMS reference lookup)")
	res, e := client.Do(ctx, req)
	if e != nil {
		return nil, errors.New("reference unavailable")
	}
	defer res.Body.Close()
	var v struct {
		Query struct {
			Search []Article `json:"search"`
		} `json:"query"`
	}
	media, _, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || res.StatusCode != http.StatusOK {
		return nil, unavailable
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, (128<<10)+1))
	if err != nil || len(body) > 128<<10 || json.Unmarshal(body, &v) != nil || len(v.Query.Search) == 0 {
		return nil, errors.New("no reference results")
	}
	var rows []Article
	for _, a := range v.Query.Search {
		if a.Title == "" || len(a.Title) > 512 {
			continue
		}
		a.Snippet = clipped(html.UnescapeString(tags.ReplaceAllString(a.Snippet, "")), 230)
		a.Source = "https://zh.wikipedia.org/wiki/" + url.PathEscape(a.Title)
		a.Title = clipped(a.Title, 120)
		rows = append(rows, a)
		if len(rows) == 5 {
			break
		}
	}
	if len(rows) == 0 {
		return nil, unavailable
	}
	return rows, nil
}
