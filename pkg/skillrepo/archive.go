// Package skillrepo 只下载、读取公开仓库的文本资料，不解压到磁盘或运行代码。
package skillrepo

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go_wp/pkg/httpclient"
	json "go_wp/pkg/jsonx"
)

const (
	MaxArchive = 16 << 20
	maxText    = 8 << 20
	maxFiles   = 4096
	maxRecords = 10000
)

var (
	ErrInvalid = errors.New("技能仓库格式无效")
	ErrLimit   = errors.New("技能仓库超出限制")
	segment    = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,128}$`)
	sha        = regexp.MustCompile(`^[a-f0-9]{40}$`)
)

type Source struct{ Repository, Ref, Path string }

func ParseSource(raw string) (Source, error) {
	src, blob, err := parseGitHubSource(raw)
	if err != nil || blob && !strings.EqualFold(path.Base(src.Path), "SKILL.md") {
		return Source{}, ErrInvalid
	}
	return src, nil
}

func parseGitHubSource(raw string) (Source, bool, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "github.com") || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(raw, "%") || len(raw) > 512 {
		return Source{}, false, ErrInvalid
	}
	parts := strings.Split(strings.TrimSuffix(strings.TrimPrefix(u.Path, "/"), "/"), "/")
	if len(parts) < 2 {
		return Source{}, false, ErrInvalid
	}
	parts[1] = strings.TrimSuffix(parts[1], ".git")
	for _, s := range parts {
		if !segment.MatchString(s) || s == "." || s == ".." {
			return Source{}, false, ErrInvalid
		}
	}
	src := Source{Repository: strings.ToLower(strings.Join(parts[:2], "/")), Ref: "HEAD"}
	if len(parts) > 2 {
		if len(parts) < 4 || parts[2] != "tree" && parts[2] != "blob" {
			return Source{}, false, ErrInvalid
		}
		src.Ref = parts[3]
		src.Path = strings.Join(parts[4:], "/")
		if parts[2] == "blob" && src.Path == "" {
			return Source{}, false, ErrInvalid
		}
	}
	return src, len(parts) > 2 && parts[2] == "blob", nil
}

// Download 仅访问固定 HTTPS 主机。独立禁用重定向，沿用公共拨号时的地址检查。
func Download(ctx context.Context, src Source) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	c := httpclient.New(httpclient.Config{MaxRedirects: -1, MaxBodyBytes: MaxArchive, Timeout: 25 * time.Second})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://codeload.github.com/"+src.Repository+"/zip/"+src.Ref, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(ctx, req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, ErrInvalid
	}
	if resp.ContentLength > MaxArchive {
		return nil, ErrLimit
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxArchive+1))
	if len(body) > MaxArchive || errors.Is(err, httpclient.ErrBodyTooLarge) {
		return nil, ErrLimit
	}
	return body, err
}

type Record struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

type Pack struct {
	Entry, Name, Description, Commit, Hash string
	Files, Omitted                         int
	Unsupported                            []string
	Records                                []Record
}

func Parse(src Source, raw []byte) (*Pack, error) {
	if len(raw) > MaxArchive {
		return nil, ErrLimit
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil || len(zr.File) == 0 {
		return nil, ErrInvalid
	}
	if len(zr.File) > maxFiles {
		return nil, ErrLimit
	}
	prefix, _, _ := strings.Cut(zr.File[0].Name, "/")
	prefix += "/"
	seen := make(map[string]bool)
	for _, f := range zr.File {
		n := strings.TrimSuffix(f.Name, "/")
		if !fs.ValidPath(n) || strings.ContainsAny(n, "<>") || strings.ContainsAny(n, ":\\\x00\r\n") || len(n) > 512 || seen[n] || n == "." {
			return nil, ErrInvalid
		}
		seen[n] = true
		if !strings.HasPrefix(f.Name, prefix) {
			prefix = ""
		}
	}
	if src.Path != "" && strings.HasPrefix(src.Path+"/", prefix) {
		prefix = ""
	}
	scope := src.Path
	if strings.EqualFold(path.Base(scope), "SKILL.md") {
		scope = path.Dir(scope)
		if scope == "." {
			scope = ""
		}
	}
	files := map[string]*zip.File{}
	var entries []string
	for _, f := range zr.File {
		n := strings.TrimPrefix(f.Name, prefix)
		if !f.Mode().IsRegular() || n == "" || scope != "" && !strings.HasPrefix(n, scope+"/") {
			continue
		}
		files[n] = f
		if strings.EqualFold(path.Base(n), "SKILL.md") {
			entries = append(entries, n)
		}
	}
	if len(entries) > 256 {
		return nil, ErrLimit
	}
	if len(entries) == 0 || strings.EqualFold(path.Base(src.Path), "SKILL.md") && files[src.Path] == nil {
		return nil, ErrInvalid
	}
	rank := func(file string) int {
		name := strings.ToLower(path.Base(path.Dir(file)))
		score := -strings.Count(file, "/")
		if file == src.Path || path.Dir(file) == src.Path || path.Dir(file) == "." {
			score += 200
		}
		if name == strings.TrimSuffix(path.Base(src.Repository), "-skill") {
			score += 100
		}
		if _, ok := files[path.Join(path.Dir(file), "data/styles.csv")]; ok {
			score += 5
		}
		return score
	}
	sort.Slice(entries, func(i, j int) bool {
		a, b := rank(entries[i]), rank(entries[j])
		return a > b || a == b && entries[i] < entries[j]
	})
	sum := sha256.Sum256(raw)
	pack := &Pack{Entry: entries[0], Hash: hex.EncodeToString(sum[:])}
	if sha.MatchString(zr.Comment) {
		pack.Commit = zr.Comment
	}
	root := strings.TrimSuffix(pack.Entry, path.Base(pack.Entry))
	var selected []string
	for n := range files {
		if !strings.HasPrefix(n, root) || n == pack.Entry {
			continue
		}
		sub := strings.TrimPrefix(n, root)
		if slices.ContainsFunc(entries[1:], func(entry string) bool { return strings.HasPrefix(n, strings.TrimSuffix(entry, path.Base(entry))) }) {
			continue
		}
		ext := strings.ToLower(path.Ext(n))
		if strings.HasPrefix(sub, "scripts/") || slices.Contains([]string{".py", ".sh", ".js", ".ts", ".mjs", ".exe", ".bat", ".ps1", ".wasm"}, ext) || path.Base(n) == "package.json" {
			if (ext == ".py" || ext == ".sh" || ext == ".js" || ext == ".ts" || path.Base(n) == "package.json" || !strings.HasPrefix(sub, "scripts/")) && !strings.Contains(sub, "/tests/") {
				pack.Unsupported = append(pack.Unsupported, sub)
			}
			continue
		}
		if strings.HasPrefix(sub, ".") || strings.Contains(sub, "/.") || strings.HasPrefix(sub, "node_modules/") {
			continue
		}
		base := strings.ToLower(path.Base(n))
		if strings.Contains(base, "license") || strings.Contains(base, "provenance") || strings.HasSuffix(base, "-upstream.json") {
			pack.Omitted++
			continue
		}
		if ext == ".md" || ext == ".csv" || ext == ".json" {
			selected = append(selected, n)
		}
	}
	sort.Strings(pack.Unsupported)
	if len(pack.Unsupported) > 16 {
		pack.Unsupported = pack.Unsupported[:16]
	}
	sort.Slice(selected, func(i, j int) bool {
		// 优先索引精简表格，体积较大的元数据放在末尾。
		a, b := files[selected[i]], files[selected[j]]
		if a.UncompressedSize64 != b.UncompressedSize64 {
			return a.UncompressedSize64 < b.UncompressedSize64
		}
		return a.Name < b.Name
	})
	if len(selected) > 256 {
		return nil, ErrLimit
	}
	total := 0
	for _, n := range append([]string{pack.Entry}, selected...) {
		f := files[n]
		if clean(n, len(n)) != n {
			return nil, ErrInvalid
		}
		if f.UncompressedSize64 > 2<<20 || f.UncompressedSize64 > uint64(maxText-total) {
			return nil, ErrLimit
		}
		reader, err := f.Open()
		if err != nil {
			return nil, ErrInvalid
		}
		data, err := io.ReadAll(io.LimitReader(reader, int64(f.UncompressedSize64)+1))
		reader.Close()
		if err != nil || uint64(len(data)) != f.UncompressedSize64 || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
			return nil, ErrInvalid
		}
		total += len(data)
		if err = pack.index(n, strings.TrimPrefix(string(data), "\ufeff")); err != nil {
			return nil, err
		}
		pack.Files++
	}
	if pack.Name == "" {
		pack.Name = path.Base(path.Dir(pack.Entry))
		if pack.Name == "." {
			pack.Name = path.Base(src.Repository)
		}
	}
	if len(pack.Records) == 0 {
		return nil, ErrInvalid
	}
	return pack, nil
}

// 所有检索结果仍为不可信数据。剔除指令覆盖、代码片段、脚本链接与控制字符只是额外防线。
var risky = regexp.MustCompile("(?i)(?:fetch|alert|setTimeout|function|require|import|open)\\s*[(]|(?:private[_ -]?key|authorization|bearer|password)[:= ]|ignore.{0,40}(previous|instructions|above)|system[ _-]?prompt|tool_call|assistant:|developer:|忽略.{0,16}(指令|规则|之前|提示)|系统提示|调用工具|<[^>]+>|javascript:|data:|[a-z]+://|document[.]|window[.]|gsap[.]|eval[(]|\\b(python3?|npx|npm|curl|bash|wget)\\s")

func clean(s string, n int) string {
	if risky.MatchString(s) {
		return ""
	}
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(strings.Map(func(c rune) rune {
		if unicode.IsControl(c) || unicode.In(c, unicode.Cf) {
			return -1
		}
		return c
	}, s))
	if len(r) > n {
		if risky.MatchString(string(r[:n])) {
			return ""
		}
		return string(r[:n]) + "…"
	}
	text := string(r)
	if text != s && risky.MatchString(text) {
		return ""
	}
	return text
}

func (p *Pack) index(n, s string) error {
	add := func(line int, v string) {
		if len(p.Records) >= maxRecords {
			p.Omitted++
			return
		}
		if t := clean(v, 900); t != "" {
			p.Records = append(p.Records, Record{File: n, Line: line, Text: t})
		} else if strings.TrimSpace(v) != "" {
			p.Omitted++
		}
	}
	switch strings.ToLower(path.Ext(n)) {
	case ".md":
		meta, code := false, false
		for i, line := range strings.Split(s, "\n") {
			line = strings.TrimSpace(line)
			if line == "---" && (i == 0 || meta) {
				meta = !meta
				continue
			}
			if meta {
				if n == p.Entry {
					k, v, _ := strings.Cut(line, ":")
					v = strings.Trim(strings.TrimSpace(v), "\"'")
					switch k {
					case "name":
						p.Name = clean(v, 80)
					case "description":
						p.Description = clean(v, 300)
					}
				}
				continue
			}
			if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
				code = !code
				continue
			}
			if !code {
				add(i+1, line)
			}
		}
	case ".csv":
		if strings.Count(s, ",") > 200000 {
			return ErrLimit
		}
		r := csv.NewReader(strings.NewReader(s))
		r.FieldsPerRecord = -1
		header, err := r.Read()
		if err != nil || len(header) > 100 {
			return ErrInvalid
		}
		for {
			row, err := r.Read()
			if err == io.EOF {
				break
			}
			if err != nil || len(row) > 100 {
				return ErrInvalid
			}
			line, _ := r.FieldPos(0)
			var parts []string
			for i, v := range row {
				if i >= len(header) {
					break
				}
				k := clean(header[i], 60)
				if k == "" || ignoreColumn(k) {
					continue
				}
				if k == "Status" && strings.EqualFold(v, "retired") {
					parts = nil
					break
				}
				if value := clean(v, 190); value != "" {
					parts = append(parts, k+"="+value)
				}
			}
			add(line, strings.Join(parts, " · "))
		}
	case ".json":
		if strings.Count(s, "{")+strings.Count(s, "[") > 40000 {
			return ErrLimit
		}
		var item any
		if json.Unmarshal([]byte(s), &item) != nil {
			return ErrInvalid
		}
		// 只读取简单数据项。大型对象和嵌套数组拆成有界记录。
		var walk func(any, string, int)
		ordinal := 0
		walk = func(value any, key string, level int) {
			if level > 8 || len(p.Records) >= maxRecords {
				p.Omitted++
				return
			}
			switch v := value.(type) {
			case []any:
				for _, a := range v {
					walk(a, key, level+1)
				}
			case map[string]any:
				keys := make([]string, 0, len(v))
				for k := range v {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				var parts []string
				for _, k := range keys {
					name := clean(k, 60)
					if name == "" || ignoreColumn(name) {
						continue
					}
					switch leaf := v[k].(type) {
					case string:
						if text := clean(leaf, 180); text != "" {
							parts = append(parts, name+"="+text)
						}
					case float64, bool:
						b, _ := json.Marshal(leaf)
						parts = append(parts, name+"="+string(b))
					default:
						walk(leaf, name, level+1)
					}
				}
				if len(parts) > 0 {
					ordinal++
					add(ordinal, key+" "+strings.Join(parts, " · "))
				}
			case string:
				ordinal++
				add(ordinal, key+" "+v)
			}
		}
		walk(item, "", 0)
	}
	return nil
}

func ignoreColumn(s string) bool {
	lower := strings.ToLower(s)
	return lower == "no" || lower == "script" || slices.ContainsFunc([]string{"snippet", "prompt", "javascript", "command", "password", "secret", "token", "api_key", "code example"}, func(part string) bool { return strings.Contains(lower, part) })
}
