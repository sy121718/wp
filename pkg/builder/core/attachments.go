package core

// AttachmentKey 是编译上下文的类型化扩展槽键：core 只提供存储机制，
// 不识别任何业务实体；业务键与业务类型由应用/内部 builder 层定义。
type AttachmentKey[T any] struct {
	name string
}

func NewAttachmentKey[T any](name string) AttachmentKey[T] {
	return AttachmentKey[T]{name: name}
}

type attachmentStore struct {
	values map[string]any
}

// SetAttachment 把业务扩展值放入共享扩展槽；派生上下文按值复制时共享同一存储。
func SetAttachment[T any](ctx *RenderContext, key AttachmentKey[T], value T) {
	if ctx == nil || key.name == "" {
		return
	}
	if ctx.attachments == nil {
		ctx.attachments = &attachmentStore{values: map[string]any{}}
	}
	ctx.attachments.values[key.name] = value
}

// Attachment 读取泛型扩展槽；缺失或类型不匹配返回零值与 false。
func Attachment[T any](ctx *RenderContext, key AttachmentKey[T]) (zero T, ok bool) {
	if ctx == nil || ctx.attachments == nil || key.name == "" {
		return zero, false
	}
	v, found := ctx.attachments.values[key.name]
	if !found {
		return zero, false
	}
	typed, ok := v.(T)
	if !ok {
		return zero, false
	}
	return typed, true
}
