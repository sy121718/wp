package utils

// AnySlice 把具体元素类型的切片投影成 []any。
//
// 列表页与 JSON 出口常把业务行交给模板/通用载荷（它们只认 any），
// 各模块此前各抄了一份 toAnySlice / toAnyRows；这里保留唯一实现。
// 空输入返回非 nil 的空切片，与旧实现一致（模板迭代与 JSON 序列化都不区分）。
func AnySlice[T any](in []T) []any {
	out := make([]any, 0, len(in))
	for i := range in {
		out = append(out, in[i])
	}
	return out
}
