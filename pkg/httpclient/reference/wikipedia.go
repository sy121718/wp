// Package reference 只向固定的公开资料库发送用户明确指定的检索词。
package reference

import (
	"context"
	"errors"
	"go_wp/pkg/httpclient"
	json "go_wp/pkg/jsonx"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"time"
)

type Article struct {
	Title   string `json:"title"`
	Snippet string `json:"snippet"`
	Source  string `json:"source"`
}

var tags = regexp.MustCompile("<[^>]*>")
var client = httpclient.New(httpclient.Config{Timeout: 8 * time.Second, MaxBodyBytes: 128 << 10, MaxRedirects: -1, Retry: httpclient.RetryPolicy{MaxAttempts: 1}})

func Wikipedia(ctx context.Context, term string) ([]Article, error) {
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
	if res.StatusCode != 200 || json.UnmarshalRead(res.Body, &v) != nil || len(v.Query.Search) == 0 {
		return nil, errors.New("no reference results")
	}
	for i := range v.Query.Search {
		a := &v.Query.Search[i]
		a.Snippet = html.UnescapeString(tags.ReplaceAllString(a.Snippet, ""))
		a.Source = "https://zh.wikipedia.org/wiki/" + url.PathEscape(a.Title)
	}
	return v.Query.Search, nil
}
