package aicontract

import (
	"context"

	aidto "go_wp/internal/module/ai/dto"
)

// WorkbenchProject 是 AI 工作台可见的工程摘要（解耦 project 模块，直透 DTO 类型别名）。
type WorkbenchProject = aidto.WorkbenchProjectItem

// WorkbenchSkill 是 AI 工作台可见的技能摘要（解耦 skill 模块，直透 DTO 类型别名）。
type WorkbenchSkill = aidto.WorkbenchSkillItem

// WorkbenchContextPort 由组合根接线，为 AI 工作台提供工程列表、启用技能清单与只读技能执行能力。
type WorkbenchContextPort interface {
	ListProjects(ctx context.Context) ([]WorkbenchProject, error)
	ListSkills(ctx context.Context, projectID string) ([]WorkbenchSkill, error)
	RunSkill(ctx context.Context, projectID, skillKey, params string, actorID uint64) (string, error)
	RecallDesign(ctx context.Context, projectID, topic, query string) (string, error)
}
