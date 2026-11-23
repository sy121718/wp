package admindto

type PermPageReq struct {
	Page  int `form:"page" json:"page" binding:"omitempty,gte=1" validate:"omitempty,gte=1"`
	Limit int `form:"limit" json:"limit" binding:"omitempty,gte=1,lte=100" validate:"omitempty,gte=1,lte=100"`
}

func (r *PermPageReq) GetPage() int {
	if r.Page < 1 {
		return 1
	}
	return r.Page
}

func (r *PermPageReq) GetLimit() int {
	if r.Limit < 1 {
		return 10
	}
	if r.Limit > 100 {
		return 100
	}
	return r.Limit
}

type PermListReq struct {
	PermPageReq
	Module  string `form:"module" json:"module" binding:"omitempty,max=50" validate:"omitempty,max=50"`
	Code    string `form:"code" json:"code" binding:"omitempty,max=100" validate:"omitempty,max=100"`
	APIPath string `form:"api_path" json:"api_path" binding:"omitempty,max=200" validate:"omitempty,max=200"`
	Status  *int   `form:"status" json:"status"`
}

type PermDetailReq struct {
	ID uint64 `form:"id" json:"id" binding:"required" validate:"required"`
}

type PermOptionsReq struct {
	Module string `form:"module" json:"module" binding:"omitempty,max=50" validate:"omitempty,max=50"`
}

type PermCreateReq struct {
	PermissionCode string `json:"permission_code" form:"permission_code" binding:"required,max=100" validate:"required,max=100"`
	PermissionName string `json:"permission_name" form:"permission_name" binding:"required,max=100" validate:"required,max=100"`
	Module         string `json:"module" form:"module" binding:"required,max=50" validate:"required,max=50"`
	APIPath        string `json:"api_path" form:"api_path" binding:"required,max=200" validate:"required,max=200"`
	APIMethod      string `json:"api_method" form:"api_method" binding:"required,oneof=GET POST" validate:"required,oneof=GET POST"`
	Status         int    `json:"status" form:"status"`
	Remark         string `json:"remark" form:"remark" binding:"omitempty,max=200" validate:"omitempty,max=200"`
}

type PermUpdateReq struct {
	ID             uint64 `json:"id" form:"id" binding:"required" validate:"required"`
	PermissionCode string `json:"permission_code" form:"permission_code" binding:"required,max=100" validate:"required,max=100"`
	PermissionName string `json:"permission_name" form:"permission_name" binding:"required,max=100" validate:"required,max=100"`
	Module         string `json:"module" form:"module" binding:"required,max=50" validate:"required,max=50"`
	APIPath        string `json:"api_path" form:"api_path" binding:"required,max=200" validate:"required,max=200"`
	APIMethod      string `json:"api_method" form:"api_method" binding:"required,oneof=GET POST" validate:"required,oneof=GET POST"`
	Status         int    `json:"status" form:"status" binding:"oneof=0 1" validate:"oneof=0 1"`
	Remark         string `json:"remark" form:"remark" binding:"omitempty,max=200" validate:"omitempty,max=200"`
}

// PermFormReq 是权限点新建 / 编辑页的共用表单：ID 为 0 时新建。
type PermFormReq struct {
	ID             uint64 `form:"id"`
	PermissionCode string `form:"permission_code" binding:"required,max=100" validate:"required,max=100"`
	PermissionName string `form:"permission_name" binding:"required,max=100" validate:"required,max=100"`
	Module         string `form:"module" binding:"required,max=50" validate:"required,max=50"`
	APIPath        string `form:"api_path" binding:"required,max=200" validate:"required,max=200"`
	APIMethod      string `form:"api_method" binding:"required,oneof=GET POST" validate:"required,oneof=GET POST"`
	Status         int    `form:"status" binding:"oneof=0 1" validate:"oneof=0 1"`
	Remark         string `form:"remark" binding:"omitempty,max=200" validate:"omitempty,max=200"`
}

type PermDeleteReq struct {
	ID  uint64   `json:"id" form:"id"`
	IDs []uint64 `json:"ids" form:"ids"`
}

// IDList 返回本次要处理的主键集合：单条传 id，批量传 ids，两者都传时以 ids 为准。
func (r *PermDeleteReq) IDList() []uint64 {
	if len(r.IDs) > 0 {
		return r.IDs
	}
	if r.ID == 0 {
		return nil
	}
	return []uint64{r.ID}
}
