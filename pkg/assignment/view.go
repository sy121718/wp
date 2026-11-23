package assignment

import "context"

// Option 是分配抽屉里的一个候选主体。
type Option struct {
	Type    string
	Key     string
	Label   string
	Checked bool
}

// FormView 是分配抽屉的通用渲染数据；业务模块只填主体与端点。
type FormView struct {
	Action    string
	CSRF      string
	ProjectID string
	RecordID  string

	Admins []Option
	Roles  []Option

	LoadErr string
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
