package jet

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	engine "go_wp/pkg/view/engine"
	"golang.org/x/net/html"
)

// 外部全选归属必须是静态表单 ID，便于逐表核对行勾选框和批量提交入口。
func validateCheckForm(_ string, props map[string]string) (string, error) {
	if expr, ok := props["checkForm"]; ok {
		id, err := strconv.Unquote(strings.TrimSpace(expr))
		if err != nil || id == "" || strings.ContainsAny(id, " \t\n\r\f") || strings.Contains(id, "{{") {
			return "", fmt.Errorf("check-form 需要非空静态表单 ID")
		}
	}
	return "", nil
}

func bindTableLayout(props map[string]string) (string, string) {
	expr := fmt.Sprintf("tableLayout(%s,%s,%s)", props["selectable"], props["actions"], props["actionsLabel"])
	props["selectable"], props["actions"], props["actionsLabel"] = "__table.Selectable", "__table.Actions", "__table.Label"
	return "__table", expr
}

func bindRowActions(parent string, _ map[string]string) (string, error) {
	if parent != "x-table" {
		return "", fmt.Errorf("只能在 x-table 内使用")
	}
	return "__table.Actions", nil
}

func bindRowCheck(parent string, props map[string]string) (string, error) {
	// 提交字段要和写入契约静态对账，动态内容只绑定到 value。
	if expr, ok := props["name"]; ok {
		name, err := strconv.Unquote(strings.TrimSpace(expr))
		if err != nil || name == "" || strings.TrimSpace(name) != name || strings.Contains(name, "{{") {
			return "", fmt.Errorf("name 需要非空静态字段名")
		}
	}
	if parent == "x-table" {
		return "__table.Selectable", nil
	}
	guard, explicit := props["selectable"]
	// 普通表格仅显式指定外部表单时默认启用。
	if !explicit && props["form"] == "" {
		return "false", nil
	}
	delete(props, "selectable")
	return guard, nil
}

func bindEmptySpan(parent string, props map[string]string) (string, error) {
	if parent == "x-table" {
		props["cols"] = "__table.Span()"
		delete(props, "selectable")
	} else if cols := strings.TrimSpace(props["cols"]); cols == "" {
		return "", fmt.Errorf("在 x-table 外必须指定 cols")
	} else if n, err := strconv.Atoi(cols); err == nil && n <= 0 {
		return "", fmt.Errorf("cols 必须为正整数")
	}
	return "", nil
}

type tableLayout struct {
	Selectable, Actions bool
	Label               string
	head                string
	span                int
}

func newTableLayout(a engine.Arguments) reflect.Value {
	a.RequireNumOfArguments("tableLayout", 3, 3)
	selectable, actions := a.Get(0), a.Get(1)
	if selectable.Kind() != reflect.Bool || actions.Kind() != reflect.Bool {
		panic(fmt.Errorf("x-table selectable 和 actions 必须为布尔值"))
	}
	l := &tableLayout{Selectable: selectable.Bool(), Actions: actions.Bool(), head: a.Runtime().PendingSlot("head")}
	if l.Actions {
		label := a.Get(2)
		if label.Kind() != reflect.String || strings.TrimSpace(label.String()) == "" {
			panic(fmt.Errorf("x-table actions-label 必须是非空字符串"))
		}
		l.Label = label.String()
	}
	return reflect.ValueOf(l)
}

// Span 仅在首次渲染空态时读取这张表的表头。忽略注释、嵌套表格与惰性模板。
func (l *tableLayout) Span() int {
	if l.span != 0 {
		return l.span
	}
	z := html.NewTokenizer(strings.NewReader(l.head))
	depth := 0
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		if kind != html.StartTagToken && kind != html.EndTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		name, more := z.TagName()
		switch string(name) {
		case "table", "template":
			if kind == html.StartTagToken {
				depth++
			} else if kind == html.EndTagToken && depth > 0 {
				depth--
			}
		case "th", "td":
			if depth != 0 || kind == html.EndTagToken {
				continue
			}
			width := 1
			for more {
				k, v, m := z.TagAttr()
				more = m
				if string(k) == "colspan" {
					n, err := strconv.Atoi(strings.TrimSpace(string(v)))
					if err != nil || n < 1 || n > 1000 {
						panic(fmt.Errorf("x-table 表头 colspan 必须在 1 到 1000 之间"))
					}
					width = n
					break
				}
			}
			l.span += width
		}
	}
	if l.Selectable {
		l.span++
	}
	if l.Actions {
		l.span++
	}
	if l.span < 1 || l.span > 1000 {
		panic(fmt.Errorf("x-table 空态跨列数必须在 1 到 1000 之间"))
	}
	return l.span
}
