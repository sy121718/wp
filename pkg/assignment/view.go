package assignment

import "context"

// Option 是分配抽屉里的一个候选主体。
type Option struct {
	Type    string
	Key     string
	Label   string
	Checked bool
}

// FormView 是分配抽屉的通用渲染数据；业务模块只填记录定位与分配主体。
type FormView struct {
	CSRF      string
	ProjectID string
	RecordID  string

	Admins []Option
	Roles  []Option

	LoadErr string
}

// Checked 把已分配主体转成 type\x00key 的勾选集合。
func Checked(subjects []Subject) map[string]bool {
	out := make(map[string]bool, len(subjects))
	for _, sub := range subjects {
		out[sub.Type+"\x00"+sub.Key] = true
	}
	return out
}

// FillOptions 用候选目录与勾选集合填出管理员与角色两栏。
func FillOptions(catalog []CatalogEntry, checked map[string]bool) (admins, roles []Option) {
	for _, entry := range catalog {
		opt := Option{Type: entry.Type, Key: entry.Key, Label: entry.Label}
		opt.Checked = checked[entry.Type+"\x00"+entry.Key]
		switch entry.Type {
		case SubjectAdmin:
			admins = append(admins, opt)
		case SubjectRole:
			roles = append(roles, opt)
		}
	}
	return admins, roles
}

// SubjectsFrom 把管理员 id 与角色 code 转成分配主体。
func SubjectsFrom(adminIDs []uint64, roleCodes []string) []Subject {
	out := make([]Subject, 0, len(adminIDs)+len(roleCodes))
	for _, id := range adminIDs {
		if sub, ok := AdminSubject(id); ok {
			out = append(out, sub)
		}
	}
	for _, code := range roleCodes {
		if code != "" {
			out = append(out, Subject{Type: SubjectRole, Key: code})
		}
	}
	return out
}

// CatalogEntry 是分配候选（管理员或角色）的展示事实。
type CatalogEntry struct {
	Type  string
	Key   string
	Label string
}

// Directory 提供分配候选；由 admin 模块实现，业务模块只依赖这个读口。
type Directory interface {
	AssignableSubjects(ctx context.Context) ([]CatalogEntry, error)
}
