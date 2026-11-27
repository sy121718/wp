package core

import (
	"strconv"
	"strings"
)

// IsTransparentColor 判断一个颜色值是否完全透明。
//
// 用途是「透明底色 = 不要底盘」这类视觉判断：口径取**完全透明**（alpha == 0），
// 半透明仍算有底盘，边框与阴影保留，否则箭头看起来像被削掉一半。
// 空值不算透明 —— 空表示「没设置」，由 CSS 变量第二参数兜底。
func IsTransparentColor(v string) bool {
	s := strings.ToLower(strings.TrimSpace(v))
	if s == "" {
		return false
	}
	if s == "transparent" || s == "none" {
		return true
	}
	if strings.HasPrefix(s, "#") {
		h := strings.TrimPrefix(s, "#")
		switch len(h) {
		case 4: // #rgba
			return h[3] == '0'
		case 8: // #rrggbbaa
			return h[6] == '0' && h[7] == '0'
		}
		return false
	}
	open := strings.Index(s, "(")
	if open < 0 || !strings.HasSuffix(s, ")") {
		return false
	}
	// rgb()/rgba()/hsl()/hsla()：alpha 要么跟在斜杠后（空格语法），要么是最后一个逗号分量。
	body := s[open+1 : len(s)-1]
	if i := strings.Index(body, "/"); i >= 0 {
		body = body[i+1:]
	} else {
		parts := strings.Split(body, ",")
		body = parts[len(parts)-1]
	}
	body = strings.TrimSuffix(strings.TrimSpace(body), "%")
	f, err := strconv.ParseFloat(body, 64)
	return err == nil && f == 0
}
