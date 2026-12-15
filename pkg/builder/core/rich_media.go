package core

import (
	"fmt"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"sync"

	"go_wp/pkg/richtext"
	"go_wp/pkg/storage/upload"
	xhtml "golang.org/x/net/html"
)

func NormalizeRichMediaURLs(src string) (string, error) {
	if !strings.Contains(strings.ToLower(src), "<img") {
		return src, nil
	}
	z := xhtml.NewTokenizer(strings.NewReader(src))
	var out strings.Builder
	index := 0
	for {
		tt := z.Next()
		if tt == xhtml.ErrorToken {
			return out.String(), nil
		}
		raw := string(z.Raw())
		if tt != xhtml.StartTagToken && tt != xhtml.SelfClosingTagToken {
			out.WriteString(raw)
			continue
		}
		tok := z.Token()
		if tok.Data != "img" {
			out.WriteString(raw)
			continue
		}
		index++
		changed := false
		hasLoading, hasDecoding := false, false
		for i := range tok.Attr {
			attr := &tok.Attr[i]
			if attr.Key == "loading" {
				hasLoading = true
				continue
			}
			if attr.Key == "decoding" {
				hasDecoding = true
				continue
			}
			if attr.Key != "src" {
				continue
			}
			if !richtext.IsSafeRichHref(attr.Val) && strings.Contains(richtext.StripHrefNoise(attr.Val), ":") {

				continue
			}
			value := strings.TrimSpace(attr.Val)
			parsed, err := url.Parse(value)
			if err != nil {
				return "", fmt.Errorf("富文本图片 %d 的 src 不是有效媒体地址", index)
			}
			if !parsed.IsAbs() && parsed.Host == "" {
				if !strings.HasPrefix(parsed.Path, "/storage/") && !strings.HasPrefix(parsed.Path, "storage/") {
					return "", fmt.Errorf("%w: 富文本图片 %d 的 src 是无法确定归属的相对地址，请选择媒体或填写完整 HTTP(S) 地址", ErrIncompleteNode, index)
				}
				if upload.StorageKey(value) == "" {
					return "", fmt.Errorf("富文本图片 %d 的 src 不是有效本地媒体地址", index)
				}
				if upload.BaseURL() == "" {
					return "", fmt.Errorf("%w: 富文本图片 %d 的 src 缺少可信媒体基址", ErrIncompleteNode, index)
				}
			}
			resolved := upload.StorageURL(value)
			if resolved == "" {
				return "", fmt.Errorf("富文本图片 %d 的 src 必须使用完整 HTTP(S) 媒体地址", index)
			}
			if attr.Val != resolved {
				attr.Val, changed = resolved, true
			}
		}
		if !hasLoading {
			tok.Attr = append(tok.Attr, xhtml.Attribute{Key: "loading", Val: "lazy"})
			changed = true
		}
		if !hasDecoding {
			tok.Attr = append(tok.Attr, xhtml.Attribute{Key: "decoding", Val: "async"})
			changed = true
		}
		if changed {
			out.WriteString(tok.String())
		} else {
			out.WriteString(raw)
		}
	}
}

type richFieldStep struct {
	index    int
	name     string
	richtext bool
}

type richTypePlan struct {
	hasWork   bool
	modeIndex int // -1 表示结构体无 Mode string 字段
	steps     []richFieldStep
}

var richPlanCache sync.Map // map[reflect.Type]*richTypePlan

func richPlanOf(t reflect.Type) *richTypePlan {
	if raw, ok := richPlanCache.Load(t); ok {
		return raw.(*richTypePlan)
	}
	plan := buildRichPlan(t, map[reflect.Type]bool{})
	actual, _ := richPlanCache.LoadOrStore(t, plan)
	return actual.(*richTypePlan)
}

func buildRichPlan(t reflect.Type, visiting map[reflect.Type]bool) *richTypePlan {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() == reflect.Slice || t.Kind() == reflect.Array {
		elem := t.Elem()
		if visiting[elem] {
			return &richTypePlan{hasWork: true, modeIndex: -1}
		}
		sub := buildRichPlan(elem, visiting)
		return &richTypePlan{hasWork: sub.hasWork, modeIndex: -1}
	}
	if t.Kind() != reflect.Struct {
		return &richTypePlan{modeIndex: -1}
	}
	if visiting[t] {
		return &richTypePlan{hasWork: true, modeIndex: -1}
	}
	visiting[t] = true
	defer delete(visiting, t)

	modeIdx := -1
	var steps []richFieldStep
	for i := 0; i < t.NumField(); i++ {
		spec := t.Field(i)
		if spec.Name == "Mode" && spec.Type.Kind() == reflect.String {
			modeIdx = i
		}
		if !spec.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(spec.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if name == "" {
			name = spec.Name
		}
		ctKind, _, _ := strings.Cut(spec.Tag.Get("ct"), ",")
		if ctKind == "richtext" && spec.Type.Kind() == reflect.String {
			steps = append(steps, richFieldStep{index: i, name: name, richtext: true})
		} else if sub := buildRichPlan(spec.Type, visiting); sub.hasWork {
			steps = append(steps, richFieldStep{index: i, name: name, richtext: false})
		}
	}
	return &richTypePlan{hasWork: len(steps) > 0, modeIndex: modeIdx, steps: steps}
}

func NormalizeRichMediaProps(props any) error {
	if props == nil {
		return nil
	}
	v := reflect.ValueOf(props)
	if !v.IsValid() || !richPlanOf(v.Type()).hasWork {
		return nil
	}
	return normalizeRichMediaValue(v, "")
}

func normalizeRichMediaValue(v reflect.Value, parent string) error {
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	if v.Kind() == reflect.Array || v.Kind() == reflect.Slice {
		n := v.Len()
		if n == 0 || !richPlanOf(v.Type().Elem()).hasWork {
			return nil
		}
		for i := 0; i < n; i++ {
			if err := normalizeRichMediaValue(v.Index(i), parent+"["+strconv.Itoa(i)+"]"); err != nil {
				return err
			}
		}
		return nil
	}
	if v.Kind() != reflect.Struct {
		return nil
	}
	plan := richPlanOf(v.Type())
	if !plan.hasWork {
		return nil
	}

	isPlain := plan.modeIndex >= 0 && v.Field(plan.modeIndex).String() == "plaintext"
	for _, step := range plan.steps {
		field := v.Field(step.index)
		if !field.CanSet() {
			continue
		}
		if step.richtext {
			if isPlain {
				continue
			}
			normalized, err := NormalizeRichMediaURLs(field.String())
			if err != nil {
				return fmt.Errorf("富文本字段 %s: %w", joinFieldPath(parent, step.name), err)
			}
			field.SetString(normalized)
		} else if err := normalizeRichMediaValue(field, joinFieldPath(parent, step.name)); err != nil {
			return err
		}
	}
	return nil
}
