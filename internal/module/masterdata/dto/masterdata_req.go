package masterdatadto

// ChangesPageQuery 是变更记录页的查询串。
//
// Page / Limit 用字符串承接：非法或缺失由页面统一回落到默认分页，不因一个坏参数拒绝整页。
type ChangesPageQuery struct {
	Project     string   `form:"project"`
	EntityType  string   `form:"-"`
	EntityTypes []string `form:"entityType"`
	EntityID    string   `form:"entityId"`
	Field       string   `form:"field"`
	Action      string   `form:"-"`
	Actions     []string `form:"action"`
	Keyword     string   `form:"keyword"`
	OperatorID  string   `form:"operatorId"`
	Since       string   `form:"since"`
	Until       string   `form:"until"`
	View        string   `form:"view"`
	Page        int      `form:"page"`
	Limit       int      `form:"limit"`
}

type ListChangeReq struct {
	ProjectID string `form:"projectId" json:"projectId"`

	EntityType  string   `form:"-" json:"entityType"`
	EntityTypes []string `form:"entityType" json:"entityTypes"`

	EntityID string `form:"entityId" json:"entityId"`

	Field string `form:"field" json:"field"`

	Action  string   `form:"-" json:"action"`
	Actions []string `form:"action" json:"actions"`

	Keyword string `form:"keyword" json:"keyword"`

	OperatorID string `form:"operatorId" json:"operatorId"`

	Since string `form:"since" json:"since"`
	Until string `form:"until" json:"until"`
	Page  int    `form:"page" json:"page"`
	Size  int    `form:"size" json:"size"`
}

type ListEntityReq struct {
	ProjectID   string   `form:"projectId" json:"projectId"`
	EntityType  string   `form:"-" json:"entityType"`
	EntityTypes []string `form:"entityType" json:"entityTypes"`
	EntityID    string   `form:"entityId" json:"entityId"`
	Field       string   `form:"field" json:"field"`
	Action      string   `form:"-" json:"action"`
	Actions     []string `form:"action" json:"actions"`
	Keyword     string   `form:"keyword" json:"keyword"`
	OperatorID  string   `form:"operatorId" json:"operatorId"`
	Since       string   `form:"since" json:"since"`
	Until       string   `form:"until" json:"until"`
	Page        int      `form:"page" json:"page"`
	Size        int      `form:"size" json:"size"`
}

type EntityTimelineReq struct {
	ProjectID  string   `form:"projectId" json:"projectId"`
	EntityType string   `form:"entityType" json:"entityType" binding:"required"`
	EntityID   string   `form:"entityId" json:"entityId" binding:"required"`
	Field      string   `form:"field" json:"field"`
	Action     string   `form:"-" json:"action"`
	Actions    []string `form:"action" json:"actions"`
	Keyword    string   `form:"keyword" json:"keyword"`
	OperatorID string   `form:"operatorId" json:"operatorId"`
	Since      string   `form:"since" json:"since"`
	Until      string   `form:"until" json:"until"`
	Page       int      `form:"page" json:"page"`
	Size       int      `form:"size" json:"size"`
}

// ChangesFilter 是变更记录页的筛选条件（已去空白，供筛选与链接构造复用）。
type ChangesFilter struct {
	EntityType  string
	EntityTypes []string
	EntityID    string
	Field       string
	Action      string
	Actions     []string
	Keyword     string
	OperatorID  string
	Since       string
	Until       string
}
