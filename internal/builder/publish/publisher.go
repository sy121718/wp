package pipeline

import (
	"context"
	"fmt"

	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	"go_wp/pkg/publish"
)

// 应用侧的发布装配：把构建器与页面文档解析注入中立发布内核。
//
// 发布内核（pkg/publish）不认识构建器与模板；这里提供它需要的两件事：
// 默认编译函数与页面访问守卫解析。

// DefaultCompile 用构建器把页面文档编译成发布 HTML。
func DefaultCompile(ctx context.Context, in publish.BuildInput) ([]byte, error) {
	page, err := builder.ParsePage(in.DocJSON)
	if err != nil {
		return nil, err
	}

	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		return nil, err
	}
	opts := append(ClientAssetOptions(),
		builder.WithContext(ctx), builder.WithCompileMode(builder.CompileModePublish),
		builder.WithComponentSet(set), builder.WithLanguage(in.Lang))
	compiled, err := builder.Compile(page, opts...)
	if err != nil {
		return nil, err
	}
	doc, err := RenderCompiledDocument(compiled, builder.CompileModePublish)
	if err != nil {
		return nil, err
	}
	return []byte(doc), nil
}

// RenderCompiledDocument 按编译模式渲染最终文档：
// 发布模式把运行时脚本外链为 /_assets/js/runtime-<hash>.js（defer），
// 预览/画布保持内联脚本不变。
func RenderCompiledDocument(compiled *builder.CompiledPage, mode builder.CompileMode) (string, error) {
	if compiled == nil {
		return "", fmt.Errorf("编译产物为空")
	}
	if mode == builder.CompileModePublish && !compiled.PreviewReadOnly {
		script, err := compiled.RuntimeScript()
		if err != nil {
			return "", err
		}
		if script != "" {
			url, aerr := publish.EnsureRuntimeAsset(script)
			if aerr != nil {
				return "", aerr
			}
			return builder.RenderDocumentWithRuntime(compiled, url)
		}
	}
	return builder.RenderDocument(compiled)
}

// PageGuardFunc 是应用侧的页面守卫解析实现（页面文档 → 守卫文件 + 访问级别）。
func PageGuardFunc(docJSON []byte, lang string) (map[string][]byte, *publish.ManifestAccess, error) {
	entries, access, err := PageGuardEntries(docJSON, lang)
	if err != nil {
		return nil, nil, err
	}
	return entries, access, nil
}

// NewPublisher 装配发布内核：注入应用编译与守卫解析。
func NewPublisher(store publish.Store, pub publish.PublicationStore, opts ...publish.Option) *publish.Publisher {
	return publish.NewPublisher(store, pub, PageGuardFunc, opts...)
}
