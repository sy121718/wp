package userdto

import (
	"bytes"
	"strconv"
	"strings"

	userenums "go_wp/internal/module/user/enums"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/utils"
	"go_wp/pkg/web/bulkids"
)

const (
	EmailVerifiedAll = 0
	EmailVerifiedYes = 1
	EmailVerifiedNo  = 2
)

type CustomerListReq struct {
	Keyword string

	Status int

	EmailVerified int

	RegisteredFrom *utils.JSONTime
	RegisteredTo   *utils.JSONTime

	LockedOnly bool

	UserIDs []int64
	Page    int
	Offset  int
	Limit   int
}

// SiteLocaleQuery 是访客面读写接口的查询串输入：只带界面语言。
type SiteLocaleQuery struct {
	Lang string `form:"lang"`
}

// CustomerListQuery 是客户列表 JSON 接口的查询串输入，字段按原样交控制器解析。
type CustomerListQuery struct {
	Keyword        string `form:"keyword"`
	Status         string `form:"status"`
	EmailVerified  string `form:"emailVerified"`
	RegisteredFrom string `form:"registeredFrom"`
	RegisteredTo   string `form:"registeredTo"`
	Offset         string `form:"offset"`
	Limit          string `form:"limit"`
}

// CustomerIDQuery 是客户详情 JSON 接口的查询串输入。
type CustomerIDQuery struct {
	CustomerID string `form:"customerId"`
}

// CustomersPageQuery 是客户列表页的查询串输入。
type CustomersPageQuery struct {
	Project        string   `form:"project"`
	Keyword        string   `form:"keyword"`
	Status         string   `form:"status"`
	EmailVerified  string   `form:"emailVerified"`
	Locked         string   `form:"locked"`
	RegisteredFrom string   `form:"registeredFrom"`
	RegisteredTo   string   `form:"registeredTo"`
	Segment        string   `form:"segment"`
	SegmentFrom    string   `form:"segmentFrom"`
	SegmentTo      string   `form:"segmentTo"`
	MinOrders      string   `form:"minOrders"`
	Rfm            string   `form:"rfm"`
	Activity       string   `form:"activity"`
	Churn          string   `form:"churn"`
	Tier           string   `form:"-"`
	Tiers          []string `form:"tier"`
	Page           int      `form:"page"`
	Limit          int      `form:"limit"`
}

// CustomerDetailPageQuery 是客户详情页的查询串输入：
// 除详情自身参数外，还带回列表筛选键用于「返回列表」。
type CustomerDetailPageQuery struct {
	ID             string `form:"id"`
	Project        string `form:"project"`
	Keyword        string `form:"keyword"`
	Status         string `form:"status"`
	EmailVerified  string `form:"emailVerified"`
	Locked         string `form:"locked"`
	RegisteredFrom string `form:"registeredFrom"`
	RegisteredTo   string `form:"registeredTo"`
	Page           string `form:"page"`
	Limit          string `form:"limit"`
}

// CustomerRangePageQuery 是概览/群组/ RFM 页共用的范围查询串输入。
type CustomerRangePageQuery struct {
	Range   string `form:"range"`
	From    string `form:"from"`
	To      string `form:"to"`
	Project string `form:"project"`
}

// CustomerRfmPageQuery 是 RFM 页的查询串输入。
type CustomerRfmPageQuery struct {
	Project string `form:"project"`
	Range   string `form:"range"`
	From    string `form:"from"`
	To      string `form:"to"`
	Segment string `form:"segment"`
	Page    int    `form:"page"`
	Limit   int    `form:"limit"`
}

const CustomerStatusAll = -1

type CustomerStatusReq struct {
	CustomerID uint64
	Status     int
}

type CustomerUnlockReq struct {
	CustomerID uint64 `json:"customerId" form:"customerId"`
}

type CustomerBulkUnlockReq struct {
	IDs []uint64 `json:"ids,case:strict" form:"ids" binding:"required,min=1"`
}

func (r *CustomerBulkUnlockReq) UnmarshalJSON(data []byte) error {
	type plain CustomerBulkUnlockReq
	var decoded plain
	if err := json.Unmarshal(data, &decoded, json.RejectUnknownMembers(true)); err != nil || decoded.IDs == nil {
		return userenums.Err(userenums.ErrInvalidParam)
	}
	*r = CustomerBulkUnlockReq(decoded)
	return nil
}

func (r CustomerBulkUnlockReq) CustomerBulkValues() ([]uint64, int, error) {
	ids, err := normalizeCustomerBulkIDs(r.IDs)
	return ids, 0, err
}

type CustomerBulkStatusReq struct {
	IDs    []uint64 `json:"ids,case:strict" form:"ids" binding:"required,min=1"`
	Status *int     `json:"status,case:strict" form:"status" binding:"required"`
}

func (r *CustomerBulkStatusReq) UnmarshalJSON(data []byte) error {

	var fields struct {
		IDs    json.RawMessage `json:"ids,case:strict"`
		Status json.RawMessage `json:"status,case:strict"`
	}
	if err := json.Unmarshal(data, &fields, json.RejectUnknownMembers(true)); err != nil ||
		bytes.Equal(bytes.TrimSpace(fields.IDs), []byte("null")) || bytes.Equal(bytes.TrimSpace(fields.Status), []byte("null")) {
		return userenums.Err(userenums.ErrInvalidParam)
	}
	var decoded CustomerBulkStatusReq
	if err := json.Unmarshal(fields.IDs, &decoded.IDs); err != nil {
		return userenums.Err(userenums.ErrInvalidParam)
	}
	if err := json.Unmarshal(fields.Status, &decoded.Status); err != nil ||
		decoded.Status == nil || (*decoded.Status != userenums.StatusActive && *decoded.Status != userenums.StatusDisabled) {
		return userenums.Err(userenums.ErrCustomerStatusInvalid)
	}
	*r = decoded
	return nil
}

func (r CustomerBulkStatusReq) CustomerBulkValues() ([]uint64, int, error) {
	if r.Status == nil {
		return nil, 0, userenums.Err(userenums.ErrCustomerStatusInvalid)
	}
	ids, err := normalizeCustomerBulkIDs(r.IDs)
	return ids, *r.Status, err
}

func normalizeCustomerBulkIDs(input []uint64) ([]uint64, error) {
	idsText := make([]string, len(input))
	for i, id := range input {
		idsText[i] = strconv.FormatUint(id, 10)
	}
	normalized, err := bulkids.Normalize(idsText)
	if err != nil {
		return nil, err
	}
	if len(normalized) == 0 {
		return nil, userenums.Err(userenums.ErrInvalidParam)
	}
	ids := make([]uint64, len(normalized))
	for i, id := range normalized {
		ids[i], _ = strconv.ParseUint(id, 10, 64)
	}
	return ids, nil
}

// CustomerCreateForm 是后台「新建客户」抽屉的提交表单。
// 密码留空表示由服务端生成：生成值只在创建回执里出现一次，不落日志、不回读。
type CustomerCreateReq struct {
	Email       string
	Username    string
	DisplayName string
	Phone       string
	Password    string
	Remark      string
}

type CustomerCreateForm struct {
	Email       string `form:"email" binding:"required,email,max=100"`
	Username    string `form:"username" binding:"max=60"`
	DisplayName string `form:"displayName" binding:"max=250"`
	Phone       string `form:"phone" binding:"max=40"`
	Password    string `form:"password" binding:"max=72"`
	Remark      string `form:"remark" binding:"max=500"`
}

// Normalize 统一去空白：邮箱/用户名/手机号两端空格会让唯一性判断出错。
func (f *CustomerCreateForm) Normalize() {
	f.Email = strings.TrimSpace(f.Email)
	f.Username = strings.TrimSpace(f.Username)
	f.DisplayName = strings.TrimSpace(f.DisplayName)
	f.Phone = strings.TrimSpace(f.Phone)
	f.Remark = strings.TrimSpace(f.Remark)
}

// CustomerExportQuery 复用客户列表筛选，额外声明下载格式、字段和指定行。
type CustomerExportQuery struct {
	CustomersPageQuery
	IDs    []string `form:"ids"`
	Fields []string `form:"fields"`
	Format string   `form:"format"`
}
