package admindto

// MenuPageListReq 是菜单列表页的查询串输入。
type MenuPageListReq struct {
	Page    int    `form:"page" binding:"omitempty,gte=1" validate:"omitempty,gte=1"`
	Limit   int    `form:"limit" binding:"omitempty,gte=1,lte=100" validate:"omitempty,gte=1,lte=100"`
	Keyword string `form:"keyword" binding:"omitempty,max=50" validate:"omitempty,max=50"`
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
	Title string `json:"title" form:"title" binding:"required,max=50" validate:"required,max=50"`

	ParentID uint64 `json:"parent_id" form:"parent_id"`
	Type     int    `json:"type" form:"type" binding:"required,oneof=1 2 5" validate:"required,oneof=1 2 5"`

	Route       string `json:"route" form:"route" binding:"omitempty,max=220" validate:"omitempty,max=220"`
	ExternalURL string `json:"external_url" form:"external_url" binding:"omitempty,max=300" validate:"omitempty,max=300"`
	Icon        string `json:"icon" form:"icon" binding:"omitempty,max=50" validate:"omitempty,max=50"`
	Status      *int   `json:"status" form:"status" binding:"omitempty,oneof=0 1" validate:"omitempty,oneof=0 1"`
	IsHidden    int    `json:"is_hidden" form:"is_hidden" binding:"oneof=0 1" validate:"oneof=0 1"`

	SortOrder int    `json:"sort_order" form:"sort_order"`
	Remark    string `json:"remark" form:"remark" binding:"omitempty,max=200" validate:"omitempty,max=200"`
}

type MenuUpdateReq struct {
	ID uint64 `json:"id" form:"id" binding:"required" validate:"required"`

	Title string `json:"title" form:"title" binding:"required,max=50" validate:"required,max=50"`

	ParentID uint64 `json:"parent_id" form:"parent_id"`
	Type     int    `json:"type" form:"type" binding:"required,oneof=1 2 5" validate:"required,oneof=1 2 5"`

	Route       string `json:"route" form:"route" binding:"omitempty,max=220" validate:"omitempty,max=220"`
	ExternalURL string `json:"external_url" form:"external_url" binding:"omitempty,max=300" validate:"omitempty,max=300"`
	Icon        string `json:"icon" form:"icon" binding:"omitempty,max=50" validate:"omitempty,max=50"`
	Status      int    `json:"status" form:"status" binding:"oneof=0 1" validate:"oneof=0 1"`
	IsHidden    int    `json:"is_hidden" form:"is_hidden" binding:"oneof=0 1" validate:"oneof=0 1"`

	SortOrder int    `json:"sort_order" form:"sort_order"`
	Remark    string `json:"remark" form:"remark" binding:"omitempty,max=200" validate:"omitempty,max=200"`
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
