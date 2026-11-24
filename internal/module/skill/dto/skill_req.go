package skilldto

// SkillPageQuery 是 Skills 页的工程查询串。
type SkillPageQuery struct {
	Project string `form:"project"`
}

// SkillToggleReq 是启停技能的请求。
type SkillToggleReq struct {
	Project string `form:"project" binding:"required"`
	Skill   string `form:"skill" binding:"required,max=100"`
	Enabled string `form:"enabled" binding:"required,oneof=true false"`
}

// SkillRunReq 是运行技能的请求；params 为 JSON 对象。
type SkillRunReq struct {
	Project string `form:"project" binding:"required"`
	Skill   string `form:"skill" binding:"required,max=100"`
	Params  string `form:"params" binding:"omitempty,max=8000"`
}
