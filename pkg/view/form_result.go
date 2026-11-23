package view

// FormWriteResultView 是实体表单共用成功片段的导航目标。
// Next 选去向，Project 可选（列表按工程筛选时带回）。
type FormWriteResultView struct {
	Next    string
	Project string
}
