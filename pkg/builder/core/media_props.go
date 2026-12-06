package core

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"

	"go_wp/pkg/storage/upload"
)

type mediaStepKind uint8

const (
	mediaStepSingle mediaStepKind = iota + 1 // ct:"media" string
	mediaStepList                            // ct:"medialist" []string
	mediaStepNested                          // 含子媒体字段的结构体 / 指针 / 切片 / 数组
)

type mediaFieldStep struct {
	index int
	name  string
	kind  mediaStepKind
}

type mediaTypePlan struct {
	hasWork bool
	steps   []mediaFieldStep
}

var mediaPlanCache sync.Map // map[reflect.Type]*mediaTypePlan

func mediaPlanOf(t reflect.Type) *mediaTypePlan {
	if raw, ok := mediaPlanCache.Load(t); ok {
		return raw.(*mediaTypePlan)
	}
	plan := buildMediaPlan(t, map[reflect.Type]bool{})
	actual, _ := mediaPlanCache.LoadOrStore(t, plan)
	return actual.(*mediaTypePlan)
}

func buildMediaPlan(t reflect.Type, visiting map[reflect.Type]bool) *mediaTypePlan {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() == reflect.Slice || t.Kind() == reflect.Array {
		elem := t.Elem()
		if visiting[elem] {
			return &mediaTypePlan{hasWork: true}
		}
		sub := buildMediaPlan(elem, visiting)
		return &mediaTypePlan{hasWork: sub.hasWork}
	}
	if t.Kind() != reflect.Struct {
		return &mediaTypePlan{}
	}
	if visiting[t] {
		return &mediaTypePlan{hasWork: true}
	}
	visiting[t] = true
	defer delete(visiting, t)

	var steps []mediaFieldStep
	for i := 0; i < t.NumField(); i++ {
		spec := t.Field(i)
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
		ctLower := strings.ToLower(ctKind)
		ft := spec.Type
		switch {
		case ctLower == "media" && ft.Kind() == reflect.String:
			steps = append(steps, mediaFieldStep{index: i, name: name, kind: mediaStepSingle})
		case ctLower == "medialist" && ft.Kind() == reflect.Slice && ft.Elem().Kind() == reflect.String:
			steps = append(steps, mediaFieldStep{index: i, name: name, kind: mediaStepList})
		default:
			sub := buildMediaPlan(ft, visiting)
			if sub.hasWork {
				steps = append(steps, mediaFieldStep{index: i, name: name, kind: mediaStepNested})
			}
		}
	}
	return &mediaTypePlan{hasWork: len(steps) > 0, steps: steps}
}

func normalizeMediaProps(props any) error {
	if props == nil {
		return nil
	}
	v := reflect.ValueOf(props)
	if !v.IsValid() {
		return nil
	}
	if !mediaPlanOf(v.Type()).hasWork {
		return nil
	}
	return normalizeMediaValue(v, "")
}

func joinFieldPath(parent, name string) string {
	if parent == "" {
		return name
	}
	return parent + "." + name
}

func normalizeMediaValue(v reflect.Value, parent string) error {
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	if v.Kind() == reflect.Slice || v.Kind() == reflect.Array {
		n := v.Len()
		if n == 0 || !mediaPlanOf(v.Type().Elem()).hasWork {
			return nil
		}
		for i := 0; i < n; i++ {
			if err := normalizeMediaValue(v.Index(i), parent+"["+strconv.Itoa(i)+"]"); err != nil {
				return err
			}
		}
		return nil
	}
	if v.Kind() != reflect.Struct {
		return nil
	}
	plan := mediaPlanOf(v.Type())
	if !plan.hasWork {
		return nil
	}
	for _, step := range plan.steps {
		field := v.Field(step.index)
		if !field.CanSet() {
			continue
		}
		switch step.kind {
		case mediaStepSingle:
			raw := field.String()
			if strings.TrimSpace(raw) == "" {
				field.SetString("")
				continue
			}
			resolved := upload.StorageURL(raw)
			if resolved == "" {
				return fmt.Errorf("媒体字段 %s 必须提供完整 HTTP(S) 地址；本地媒体需配置媒体基址", joinFieldPath(parent, step.name))
			}
			field.SetString(resolved)
		case mediaStepList:
			for j := 0; j < field.Len(); j++ {
				elem := field.Index(j)
				raw := elem.String()
				if strings.TrimSpace(raw) == "" {
					elem.SetString("")
					continue
				}
				resolved := upload.StorageURL(raw)
				if resolved == "" {
					return fmt.Errorf("媒体字段 %s[%d] 必须提供完整 HTTP(S) 地址；本地媒体需配置媒体基址", joinFieldPath(parent, step.name), j)
				}
				elem.SetString(resolved)
			}
		case mediaStepNested:
			if err := normalizeMediaValue(field, joinFieldPath(parent, step.name)); err != nil {
				return err
			}
		}
	}
	return nil
}
