package admindto

import (
	"go_wp/pkg/utils"
)

type PermItem struct {
	ID             uint64          `json:"id"`
	PermissionCode string          `json:"permission_code"`
	PermissionName string          `json:"permission_name"`
	Module         string          `json:"module"`
	APIPath        string          `json:"api_path"`
	APIMethod      string          `json:"api_method"`
	Status         int             `json:"status"`
	Remark         string          `json:"remark"`
	CreateTime     *utils.JSONTime `json:"create_time"`

	// 页面反查列：该权限码被多少菜单引用、被多少主体（角色 / 直授用户）授权。JSON 出口不暴露。
	MenuRefs int `json:"-"`
	RoleRefs int `json:"-"`
}

type PermListResp struct {
	Total int64      `json:"total"`
	List  []PermItem `json:"list"`
}

type PermDetailResp struct {
	ID             uint64          `json:"id"`
	PermissionCode string          `json:"permission_code"`
	PermissionName string          `json:"permission_name"`
	Module         string          `json:"module"`
	APIPath        string          `json:"api_path"`
	APIMethod      string          `json:"api_method"`
	Status         int             `json:"status"`
	Remark         string          `json:"remark"`
	CreateTime     *utils.JSONTime `json:"create_time"`
	UpdateTime     *utils.JSONTime `json:"update_time"`
}

// PermFormPageResp 是权限点新建 / 编辑页的数据：Perm 为 nil 表示新建。
type PermFormPageResp struct {
	Perm *PermDetailResp
}

type PermOptionItem struct {
	ID             uint64 `json:"id"`
	PermissionCode string `json:"permission_code"`
	PermissionName string `json:"permission_name"`
	Module         string `json:"module"`
	APIPath        string `json:"api_path"`
	APIMethod      string `json:"api_method"`
}

type PermOptionsResp struct {
	List []PermOptionItem `json:"list"`
}

type PermCreateResp struct {
	ID uint64 `json:"id"`
}

type PermUpdateResp struct {
	ID uint64 `json:"id"`
}

type PermDeleteResp struct {
	DeletedCount int64 `json:"deleted_count"`
}

// PermChoiceItem 是权限点多选里的一项：权限码、显示名与是否已勾选。
type PermChoiceItem struct {
	Code    string
	Name    string
	Checked bool
}

// PermChoiceGroup 是按模块归组的权限点候选。
type PermChoiceGroup struct {
	Module string
	Items  []PermChoiceItem
}

type PermBrief struct {
	PermissionCode string `json:"permission_code"`
	PermissionName string `json:"permission_name"`
	APIPath        string `json:"api_path"`
	APIMethod      string `json:"api_method"`
	Status         int    `json:"status"`
}
