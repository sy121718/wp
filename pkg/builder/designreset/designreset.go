// Package designreset 只读写白名单表现属性和编辑器来源。主题缺省值由编译器解释。
package designreset

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	json "go_wp/pkg/jsonx"
)

type Options struct {
	Mode           string   `json:"mode"`
	Groups         []string `json:"groups,omitempty"`
	ComponentTypes []string `json:"componentTypes,omitempty"`
	ImportedOnly   bool     `json:"importedOnly,omitempty"`
}
type Change struct {
	NodeID        string `json:"nodeId,omitempty"`
	ComponentType string `json:"componentType,omitempty"`
	Path          string `json:"path"`
	Group         string `json:"group"`
	Source        string `json:"source"`
}
type Report struct {
	Changed    int      `json:"changed"`
	Protected  int      `json:"protected"`
	Unknown    int      `json:"unknown"`
	Components int      `json:"components"`
	Changes    []Change `json:"changes,omitempty"`
}

var groups = []string{"colors", "typography", "effects", "buttons", "entrance", "interaction", "scroll", "spacing", "responsive", "layout", "css"}
var componentName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*(\.[A-Za-z0-9_-]+)+$`)

// Groups 返回所有可选设计类别。默认策略不主动接管响应式、尺寸、定位和样式代码。
func Groups() []string { return slices.Clone(groups) }

func Validate(opt Options) error {
	switch opt.Mode {
	case "fill", "smart", "full":
	case "custom":
		if len(opt.Groups) == 0 {
			return fmt.Errorf("自定义接管需指定属性")
		}
	default:
		return fmt.Errorf("无效接管模式")
	}
	for _, g := range opt.Groups {
		if !slices.Contains(groups, g) {
			return fmt.Errorf("无效接管分组")
		}
	}
	for _, name := range opt.ComponentTypes {
		if len(name) > 128 || !componentName.MatchString(name) {
			return fmt.Errorf("无效接管组件类型")
		}
	}
	return nil
}

type property struct {
	node, kind, path, group, key string
	value                        json.RawMessage
}
type visitor func(property) (bool, error)
type object = map[string]json.RawMessage

// 编辑器以节点身份和属性相对路径定位，避免拖动、插入兄弟节点造成来源串位。
// 只存定长摘要，防止把原值、媒体或业务内容复制到元数据中。
func fingerprint(data []byte) string {
	h := sha256.Sum256(data)
	return base64.RawURLEncoding.EncodeToString(h[:16])
}
func (p property) stamp(origin string) (string, error) {
	raw := json.RawMessage(bytes.Clone(p.value))
	if err := raw.Canonicalize(); err != nil {
		return "", err
	}
	return origin + ":" + fingerprint(raw), nil
}

func source(p property, old map[string]string) (string, error) {
	s, ok := old[p.key]
	if !ok {
		return "unknown", nil
	}
	origin, _, _ := strings.Cut(s, ":")
	if origin == "import" || origin == "ai" {
		want, err := p.stamp(origin)
		if err != nil {
			return "", err
		}
		if s == want {
			return origin, nil
		}
	}
	return "manual", nil
}

// Mark 只应由可信的整站导入或新建生成文档入口调用，覆盖输入自带的来源。
func Mark(raw []byte, origin string) ([]byte, error) {
	if origin != "import" && origin != "ai" {
		return nil, fmt.Errorf("无效设计来源")
	}
	doc, err := read(raw)
	if err != nil {
		return nil, err
	}
	doc.origins = map[string]string{}
	err = doc.walk(func(p property) (bool, error) {
		s, err := p.stamp(origin)
		if err != nil {
			return false, err
		}
		doc.origins[p.key] = s
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	return doc.encode()
}

// Reconcile 使用服务端旧草稿核实来源；浏览器传入的来源不能给手改值授予可清洗资格。
// 一旦保存过手改，之后改回相同值仍受保护。
func Reconcile(previous, next []byte) ([]byte, error) {
	if !bytes.Contains(previous, []byte("designOrigins")) && !bytes.Contains(next, []byte("designOrigins")) {
		return next, nil
	}
	current, err := read(next)
	if err != nil {
		return nil, err
	}
	current.origins = map[string]string{}
	if len(previous) > 0 {
		before, err := read(previous)
		if err != nil {
			return nil, err
		}
		if len(before.origins) > 0 {
			err = current.walk(func(p property) (bool, error) {
				src, err := source(p, before.origins)
				if err != nil {
					return false, err
				}
				if src == "import" || src == "ai" {
					current.origins[p.key] = before.origins[p.key]
				} else {
					current.origins[p.key] = "manual"
				}
				return false, nil
			})
			if err != nil {
				return nil, err
			}
		}
	}
	return current.encode()
}

// Apply 返回拟写入的新文档，预览和实际执行共用这一纯函数。未命中时保持原字节。
func Apply(raw []byte, opt Options) ([]byte, Report, error) {
	var report Report
	if err := Validate(opt); err != nil {
		return nil, report, err
	}
	doc, err := read(raw)
	if err != nil {
		return nil, report, err
	}
	if len(opt.Groups) == 0 {
		opt.Groups = groups[:7]
	}
	changed := map[string]bool{}
	err = doc.walk(func(p property) (bool, error) {
		if !slices.Contains(opt.Groups, p.group) || len(opt.ComponentTypes) > 0 && !slices.Contains(opt.ComponentTypes, p.kind) {
			return false, nil
		}
		src, err := source(p, doc.origins)
		if err != nil {
			return false, err
		}
		if opt.ImportedOnly && src != "import" {
			return false, nil
		}
		if opt.Mode == "fill" || opt.Mode == "smart" && (src != "import" && src != "ai") {
			if src == "unknown" {
				report.Unknown++
			} else {
				report.Protected++
			}
			return false, nil
		}
		if p.node != "" {
			changed[p.node] = true
		}
		report.Changes = append(report.Changes, Change{NodeID: p.node, ComponentType: p.kind, Path: p.path, Group: p.group, Source: src})
		delete(doc.origins, p.key)
		return true, nil
	})
	if err != nil {
		return nil, Report{}, err
	}
	report.Changed, report.Components = len(report.Changes), len(changed)
	if report.Changed == 0 {
		return raw, report, nil
	}
	out, err := doc.encode()
	if err != nil {
		return nil, Report{}, err
	}
	return out, report, nil
}

type document struct {
	root, editor object
	origins      map[string]string
}

func read(raw []byte) (document, error) {
	var doc document
	if !json.Valid(raw) || json.Unmarshal(raw, &doc.root) != nil || doc.root == nil {
		return doc, fmt.Errorf("设计文档无效")
	}
	if v := doc.root["editor"]; v != nil {
		if err := json.Unmarshal(v, &doc.editor); err != nil {
			return doc, err
		}
		if tags := doc.editor["designOrigins"]; tags != nil {
			if err := json.Unmarshal(tags, &doc.origins); err != nil {
				return doc, err
			}
		}
	}
	return doc, nil
}
func (doc document) encode() ([]byte, error) {
	if len(doc.origins) == 0 {
		delete(doc.editor, "designOrigins")
	} else {
		if doc.editor == nil {
			doc.editor = object{}
		}
		if err := put(doc.editor, "designOrigins", doc.origins); err != nil {
			return nil, err
		}
	}
	if len(doc.editor) == 0 {
		delete(doc.root, "editor")
	} else if err := put(doc.root, "editor", doc.editor); err != nil {
		return nil, err
	}
	return json.Marshal(doc.root)
}
func put(target object, k string, v any) error {
	raw, err := json.Marshal(v)
	if err == nil {
		target[k] = raw
	}
	return err
}
func (doc document) walk(visit visitor) error {
	if _, err := walkFields(doc.root, "settings", "/settings", "", "", "", visit); err != nil {
		return err
	}
	_, err := walkNodes(doc.root, "root", "/root", 0, visit)
	return err
}
func walkNodes(parent object, key, path string, depth int, visit visitor) (bool, error) {
	if parent[key] == nil {
		return false, nil
	}
	if depth > 64 {
		return false, fmt.Errorf("组件层级过深")
	}
	var nodes []object
	if err := json.Unmarshal(parent[key], &nodes); err != nil {
		return false, err
	}
	changed := false
	for i, n := range nodes {
		var id, kind string
		if json.Unmarshal(n["id"], &id) != nil || json.Unmarshal(n["type"], &kind) != nil || id == "" || kind == "" {
			return false, fmt.Errorf("组件身份无效")
		}
		prefix := fmt.Sprintf("%s/%d", path, i)
		props, err := walkFields(n, "props", prefix+"/props", id, kind, "", visit)
		if err != nil {
			return false, err
		}
		children, err := walkNodes(n, "children", prefix+"/children", depth+1, visit)
		if err != nil {
			return false, err
		}
		changed = changed || props || children
	}
	if changed {
		return true, put(parent, key, nodes)
	}
	return false, nil
}
func walkFields(parent object, key, path, node, kind, scope string, visit visitor) (bool, error) {
	raw := parent[key]
	if len(raw) == 0 || raw[0] != '{' {
		return false, nil
	}
	var fields object
	if err := json.Unmarshal(raw, &fields); err != nil {
		return false, err
	}
	changed := false
	for _, field := range slices.Sorted(maps.Keys(fields)) {
		v := fields[field]
		if bytes.Equal(v, []byte("null")) {
			continue
		}
		if strings.ContainsAny(field, "/~") {
			continue
		}
		rel := scope + field
		group, descend := classify(kind, rel)
		if descend && v[0] == '{' {
			ok, err := walkFields(fields, field, path+"/"+field, node, kind, rel+"/", visit)
			if err != nil {
				return false, err
			}
			changed = changed || ok
			continue
		}
		if group == "" || v[0] == '{' || v[0] == '[' && field != "animationTracks" {
			continue
		}
		p := property{node: node, kind: kind, path: path + "/" + field, group: group, key: fingerprint([]byte(node + "\x00" + kind + "\x00" + rel)), value: v}
		remove, err := visit(p)
		if err != nil {
			return false, err
		}
		if remove {
			delete(fields, field)
			changed = true
		}
	}
	if changed {
		if len(fields) == 0 && scope != "" {
			delete(parent, key)
			return true, nil
		}
		if len(fields) == 0 && (key == "themeOverride" || key == "theme") {
			delete(parent, key)
			return true, nil
		}
		return true, put(parent, key, fields)
	}
	return false, nil
}
