package admindto

// MenuPageListReq 是菜单列表页的查询串输入。
type MenuPageListReq struct {
	Page    int    `form:"page" binding:"omitempty,gte=1" validate:"omitempty,gte=1"`
	Limit   int    `form:"limit" binding:"omitempty,gte=1,lte=100" validate:"omitempty,gte=1,lte=100"`
	Keyword string `form:"keyword" binding:"omitempty,max=50" validate:"omitempty,max=50"`
}

func (r *MenuPageListReq) GetPage() int {
	if r.Page < 1 {
		return 1
	}
	return r.Page
}

func (r *MenuPageListReq) GetLimit() int {
	if r.Limit < 1 {
		return 20
	}
	if r.Limit > 100 {
		return 100
	}
	return r.Limit
}

type MenuTreeReq struct {
	Status *int   `form:"status" json:"status"`
	Type   *int   `form:"type" json:"type"`
	Search string `form:"search" json:"search" binding:"omitempty,max=50" validate:"omitempty,max=50"`
}

type MenuDetailReq struct {
	ID uint64 `form:"id" json:"id" binding:"required" validate:"required"`
}

type MenuCreateReq struct {
	PermissionCodes []string `json:"permission_codes" form:"permission_codes" binding:"max=50,dive,max=100" validate:"max=50,dive,max=100"`
	Title           string   `json:"title" form:"title" binding:"required,max=50" validate:"required,max=50"`
	TitleKey        *string  `json:"title_key" form:"title_key" binding:"omitempty,max=100" validate:"omitempty,max=100"`
	ParentID        uint64   `json:"parent_id" form:"parent_id"`
	Type            int      `json:"type" form:"type" binding:"required,oneof=1 2 3 4 5" validate:"required,oneof=1 2 3 4 5"`
	Path            string   `json:"path" form:"path" binding:"omitempty,max=100" validate:"omitempty,max=100"`
	ExternalURL     string   `json:"external_url" form:"external_url" binding:"omitempty,max=300" validate:"omitempty,max=300"`
	Icon            string   `json:"icon" form:"icon" binding:"omitempty,max=50" validate:"omitempty,max=50"`
	Status          int      `json:"status" form:"status"`
	IsHidden        int      `json:"is_hidden" form:"is_hidden"`
	IsPublic        int      `json:"is_public" form:"is_public"`
	SortOrder       int      `json:"sort_order" form:"sort_order"`
	Remark          string   `json:"remark" form:"remark" binding:"omitempty,max=200" validate:"omitempty,max=200"`
}

type MenuUpdateReq struct {
	ID uint64 `json:"id" form:"id" binding:"required" validate:"required"`

	PermissionCodes []string `json:"permission_codes" form:"permission_codes" binding:"max=50,dive,max=100" validate:"max=50,dive,max=100"`
	Title           string   `json:"title" form:"title" binding:"required,max=50" validate:"required,max=50"`
	TitleKey        *string  `json:"title_key" form:"title_key" binding:"omitempty,max=100" validate:"omitempty,max=100"`
	ParentID        uint64   `json:"parent_id" form:"parent_id"`
	Type            int      `json:"type" form:"type" binding:"required,oneof=1 2 3 4 5" validate:"required,oneof=1 2 3 4 5"`
	Path            string   `json:"path" form:"path" binding:"omitempty,max=100" validate:"omitempty,max=100"`
	ExternalURL     string   `json:"external_url" form:"external_url" binding:"omitempty,max=300" validate:"omitempty,max=300"`
	Icon            string   `json:"icon" form:"icon" binding:"omitempty,max=50" validate:"omitempty,max=50"`
	Status          int      `json:"status" form:"status"`
	IsHidden        int      `json:"is_hidden" form:"is_hidden"`
	IsPublic        int      `json:"is_public" form:"is_public"`
	SortOrder       int      `json:"sort_order" form:"sort_order"`
	Remark          string   `json:"remark" form:"remark" binding:"omitempty,max=200" validate:"omitempty,max=200"`
}

// MenuUpdateFormReq 是菜单编辑表单的完整替换输入，不开放未编辑的系统字段。
type MenuUpdateFormReq struct {
	ID              uint64   `form:"id" binding:"required"`
	Title           string   `form:"title" binding:"required,max=50"`
	ParentID        uint64   `form:"parent_id"`
	Type            int      `form:"type" binding:"required,oneof=1 2 3 4 5"`
	Path            string   `form:"path" binding:"omitempty,max=100"`
	Icon            string   `form:"icon" binding:"omitempty,max=50"`
	Status          int      `form:"status" binding:"oneof=0 1"`
	SortOrder       int      `form:"sort_order"`
	Remark          string   `form:"remark" binding:"omitempty,max=200"`
	PermissionCodes []string `form:"permission_codes" binding:"max=50,dive,max=100"`
}

// MenuFormReq 是菜单新建 / 编辑页的共用表单：ID 为 0 时新建。
type MenuFormReq struct {
	ID              uint64   `form:"id"`
	Title           string   `form:"title" binding:"required,max=50"`
	ParentID        uint64   `form:"parent_id"`
	Type            int      `form:"type" binding:"required,oneof=1 2 3 4 5"`
	Path            string   `form:"path" binding:"omitempty,max=100"`
	Icon            string   `form:"icon" binding:"omitempty,max=50"`
	Status          int      `form:"status" binding:"oneof=0 1"`
	SortOrder       int      `form:"sort_order"`
	Remark          string   `form:"remark" binding:"omitempty,max=200"`
	PermissionCodes []string `form:"permission_codes" binding:"max=50,dive,max=100"`
}

type MenuDeleteReq struct {
	ID  uint64   `json:"id" form:"id"`
	IDs []uint64 `json:"ids" form:"ids"`
}

// IDList 返回本次要处理的主键集合：单条传 id，批量传 ids，两者都传时以 ids 为准。
func (r *MenuDeleteReq) IDList() []uint64 {
	if len(r.IDs) > 0 {
		return r.IDs
	}
	if r.ID == 0 {
		return nil
	}
	return []uint64{r.ID}
}
