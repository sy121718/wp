// Package csp 提供内容安全策略的请求级 nonce 传递与策略拼装。
//
// 控制面页面使用按请求生成的 nonce 放行受控的内联 <style>/<script>（例如 Trix 运行时样式、
// 富文本实时预览与预览文档）；同一请求内的中间件、视图渲染与构建器预览共用同一份 nonce。
package csp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"
)

type ctxKey struct{}

// NewNonce 生成 16 字节随机 nonce（base64 标准编码）。
func NewNonce() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand 失败时退回空串：策略里只有 nonce- 前缀会被忽略，不会放行内联。
		return ""
	}
	return base64.StdEncoding.EncodeToString(b[:])
}

// WithNonce 把请求级 nonce 写入 context。
func WithNonce(ctx context.Context, nonce string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, ctxKey{}, nonce)
}

// Nonce 读取请求级 nonce；不存在时返回空串。
func Nonce(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if v, ok := ctx.Value(ctxKey{}).(string); ok {
		return v
	}
	return ""
}

// VisitorPolicy 是访客业务页面与发布访问面共用的基线策略（允许内联脚本与样式）。
//
// 访客页面由发布管线生成或由邮件/支付模板直接渲染，存量产物含内联脚本与样式，
// 保持既有 CSP 语义不动（不在此追加 form-action 等新指令）。
const VisitorPolicy = "default-src 'self'; " +
	"script-src 'self' 'unsafe-inline'; " +
	"style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob: https:; " +
	"media-src 'self' blob: https:; " +
	"font-src 'self' data:; " +
	"object-src 'none'; " +
	"frame-ancestors 'self'; " +
	"base-uri 'self'"

// PreviewParentPolicy 是承载 srcdoc 编译邮件的后台页策略：
// 邮件 HTML 依赖内联样式属性与 <style>，父页样式策略需放宽；
// 脚本仍保持 'self'，srcdoc 内不执行内联脚本。
const PreviewParentPolicy = "default-src 'self'; " +
	"script-src 'self'; " +
	"style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob: https:; " +
	"media-src 'self' blob: https:; " +
	"font-src 'self' data:; " +
	"object-src 'none'; " +
	"form-action 'self'; " +
	"frame-ancestors 'self'; " +
	"base-uri 'self'"

// styleAttrHashes 返回控制面允许的内联 style 属性值哈希。
//
// 富文本段落对齐在内容里以 style="text-align: center|right|left" 存储，
// Trix 块渲染与编辑器序列化会把它作为 style 属性写进 DOM。
// 用 style-src-attr 'unsafe-hashes' 精确放行这几个固定值，而不是放开 unsafe-inline。
func styleAttrHashes() []string {
	values := make([]string, 0, 12)
	for _, align := range []string{"left", "center", "right"} {
		for _, raw := range []string{
			"text-align: " + align,
			"text-align: " + align + ";",
			"text-align:" + align,
			"text-align:" + align + ";",
		} {
			sum := sha256.Sum256([]byte(raw))
			values = append(values, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
		}
	}
	return values
}

// precomputedStyleAttrDirective 在包初始化期预计算 12 个对齐 style 属性 SHA-256 哈希指令，
// 避免每次构建 ControlPolicy 时重复哈希与拼接。
var precomputedStyleAttrDirective = "style-src-attr 'unsafe-hashes' " + strings.Join(styleAttrHashes(), " ")

// ControlPolicy 是后台与工作台控制面的策略：去掉 unsafe-inline，内联 <style>/<script>
// 只允许带本次请求 nonce 的标签；style 属性仅放行富文本对齐几个固定值哈希。
// CSSOM 写入（element.style.* / setProperty / cssText）不受影响。
func ControlPolicy(nonce string) string {
	script := "script-src 'self'"
	style := "style-src 'self'"
	if nonce != "" {
		script += fmt.Sprintf(" 'nonce-%s'", nonce)
		style += fmt.Sprintf(" 'nonce-%s'", nonce)
	}
	return "default-src 'self'; " +
		script + "; " +
		style + "; " +
		precomputedStyleAttrDirective + "; " +
		"img-src 'self' data: blob: https:; " +
		"media-src 'self' blob: https:; " +
		"font-src 'self' data:; " +
		"object-src 'none'; " +
		"form-action 'self'; " +
		"frame-ancestors 'self'; " +
		"base-uri 'self'"
}

// WithTurnstile 保留已有脚本 nonce 和其他指令，仅增加登录挑战所需的两个来源。
func WithTurnstile(policy string) string {
	const origin = "https://challenges.cloudflare.com"
	return strings.Replace(policy, "script-src 'self'", "script-src 'self' "+origin, 1) + "; frame-src 'self' " + origin
}
