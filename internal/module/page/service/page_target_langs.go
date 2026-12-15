package pageservice

import "context"

type targetLangsCtxKey struct{}

// withTargetLangs 把本批发布要互相链接的完整目标语种集合放进编译上下文。
func withTargetLangs(ctx context.Context, langs []string) context.Context {
	if len(langs) == 0 {
		return ctx
	}
	return context.WithValue(ctx, targetLangsCtxKey{}, append([]string(nil), langs...))
}

func targetLangsFromContext(ctx context.Context) []string {
	if ctx == nil {
		return nil
	}
	langs, _ := ctx.Value(targetLangsCtxKey{}).([]string)
	return langs
}
