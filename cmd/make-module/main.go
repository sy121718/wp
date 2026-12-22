// Command make-module 生成符合全仓架构门禁的新业务模块骨架。
//
// 用法：
//
//	go run ./cmd/make-module [-display "显示名"] <name>
//
// 生成内容：
//   - internal/module/<name>/{contract,dto,enums,model,service,inbound/http}
//   - internal/templates/admin/<name>/<name>_list.html 与 drawers/<name>_form.html（T37 标准部件）
//   - public/schema/tables/<name>_items.sql 与 public/lang/{zh-CN,en-US}/<name>.json
//
// 约定：
//   - contract 只放接口、直接引用 dto（不复制结构体）；
//   - 模块名 2–8 个小写字母/数字，保证扁平 i18n key 不超过 15 字符；
//   - 生成后打印组合根接线与权限 SQL 提示，不自动改 routers 与 sys_* 数据。
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var nameRe = regexp.MustCompile(`^[a-z][a-z0-9]{1,7}$`)

type options struct {
	name    string
	pascal  string
	display string
}

func main() {
	display := flag.String("display", "", "后台显示名（默认使用模块名）")
	flag.Parse()
	if flag.NArg() != 1 {
		fatalf("用法：go run ./cmd/make-module [-display \"显示名\"] <name>")
	}
	name := strings.TrimSpace(flag.Arg(0))
	if !nameRe.MatchString(name) {
		fatalf("模块名 %q 非法：仅允许小写字母开头、由小写字母或数字组成，长度 2~8（保证 i18n key ≤15）", name)
	}
	disp := strings.TrimSpace(*display)
	if disp == "" {
		disp = name
	}
	root, err := repoRoot()
	if err != nil {
		fatalf("%v", err)
	}
	opts := options{name: name, pascal: strings.ToUpper(name[:1]) + name[1:], display: disp}
	if err := scaffold(root, opts); err != nil {
		fatalf("%v", err)
	}
	fmt.Printf("✓ 已生成模块 %s（internal/module/%s/）\n", name, name)
	printWiring(opts)
}

func printWiring(o options) {
	base := "/admin/" + o.name
	fmt.Println("\n下一步：")
	fmt.Println("  1. 组合根 internal/routers 显式接线：")
	fmt.Printf("       %sModule := %shttp.New%sModule(%shttp.%sDeps{Platform: w.platform, Projects: w.projects.Service})\n", o.name, o.name, o.pascal, o.name, o.pascal)
	fmt.Printf("       %sModule.Setup()\n", o.name)
	fmt.Println("  2. 权限与菜单（缺了就是所有角色 403，含超管）：")
	fmt.Printf("       sys_permission: (%s.list, %s, GET)；再补 %s.create / .update / .delete\n", o.name, base, o.name)
	fmt.Printf("       sys_casbin_rule: p 策略覆盖 %s 及其 /create /update /delete\n", base)
	fmt.Println("  3. 运行：go build ./... && go test ./internal/module/" + o.name + "/...")
}

func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, statErr := os.Stat(filepath.Join(dir, "go.mod")); statErr == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("找不到 go.mod（请在仓库内运行）")
		}
		dir = parent
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}

func scaffold(root string, o options) error {
	modDir := filepath.Join(root, "internal", "module", o.name)
	if _, err := os.Stat(modDir); err == nil {
		return fmt.Errorf("模块目录已存在：internal/module/%s", o.name)
	}
	files := generatedFiles(o)
	for rel, body := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fmt.Errorf("创建目录 %s 失败: %w", filepath.Dir(path), err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			return fmt.Errorf("写入 %s 失败: %w", rel, err)
		}
	}
	return nil
}

func render(s string, o options) string {
	return strings.NewReplacer(
		"__NAME__", o.name,
		"__Name__", o.pascal,
		"__DISPLAY__", o.display,
	).Replace(s)
}

func generatedFiles(o options) map[string]string {
	n := o.name
	out := map[string]string{
		fmt.Sprintf("internal/module/%s/contract/%s_service.go", n, n):        render(contractTpl, o),
		fmt.Sprintf("internal/module/%s/dto/%s_req.go", n, n):                 render(dtoReqTpl, o),
		fmt.Sprintf("internal/module/%s/dto/%s_resp.go", n, n):                render(dtoRespTpl, o),
		fmt.Sprintf("internal/module/%s/enums/%s_enums.go", n, n):             render(enumsTpl, o),
		fmt.Sprintf("internal/module/%s/model/%s_model.go", n, n):             render(modelTpl, o),
		fmt.Sprintf("internal/module/%s/service/%s_service.go", n, n):         render(serviceTpl, o),
		fmt.Sprintf("internal/module/%s/inbound/http/%s_router.go", n, n):     render(routerTpl, o),
		fmt.Sprintf("internal/module/%s/inbound/http/%s_handle.go", n, n):     render(handleTpl, o),
		fmt.Sprintf("internal/templates/admin/%s/%s_list.html", n, n):         render(listTpl, o),
		fmt.Sprintf("internal/templates/admin/%s/drawers/%s_form.html", n, n): render(formTpl, o),
		fmt.Sprintf("public/schema/tables/%s_items.sql", n):                   render(schemaTpl, o),
		fmt.Sprintf("public/lang/zh-CN/%s.json", n):                          render(i18nZhJSONTpl, o),
		fmt.Sprintf("public/lang/en-US/%s.json", n):                          render(i18nEnJSONTpl, o),
		fmt.Sprintf("public/test/%s/rls_%s_scope_test.go", n, n):             render(rlsTestTpl, o),
	}
	return out
}

const contractTpl = `package __NAME__contract

import (
	"context"

	__NAME__dto "go_wp/internal/module/__NAME__/dto"
)

// ItemBasic 是供跨模块计算与轻列表使用的统一基础投影；contract 只做别名透传。
type ItemBasic = __NAME__dto.ItemBasic

// Service 是 __NAME__ 模块的对外契约；跨模块只经这里。
//
// 契约结构体直接引用 dto（不复制、不做字段转换）：改 dto 自动透传。
// 跨模块读口优先提供 GetBasic / ByIDs / ListAllBasic，禁止在调用方循环内 N+1 查表。
type Service interface {
	List(ctx context.Context, projectID, keyword string, page, limit int) (*__NAME__dto.PageResp, error)

	Get(ctx context.Context, projectID, id string) (*__NAME__dto.RowResp, error)

	GetBasic(ctx context.Context, projectID, id string) (*ItemBasic, error)

	ByIDs(ctx context.Context, projectID string, ids []string) (map[string]*ItemBasic, error)

	ListAllBasic(ctx context.Context, projectID string, limit int) ([]*ItemBasic, error)

	Create(ctx context.Context, req *__NAME__dto.CreateReq) (*__NAME__dto.RowResp, error)

	Update(ctx context.Context, req *__NAME__dto.UpdateReq) (*__NAME__dto.RowResp, error)

	Delete(ctx context.Context, req *__NAME__dto.DeleteReq) error
}
`

const dtoReqTpl = `package __NAME__dto

import (
	__NAME__enums "go_wp/internal/module/__NAME__/enums"
	"go_wp/pkg/validate"
)

// ListReq 是列表页查询串；分页参数用字符串承接，越界由 service 夹取。
type ListReq struct {
	ProjectID string ` + "`form:\"projectId\"`" + `
	Keyword   string ` + "`form:\"keyword\"`" + `
	Page      string ` + "`form:\"page\"`" + `
	Limit     string ` + "`form:\"limit\"`" + `
}

// FormQuery 是表单抽屉片段的查询串。
type FormQuery struct {
	ProjectID string ` + "`form:\"projectId\"`" + `
	ID        string ` + "`form:\"id\"`" + `
}

// CreateReq 是新建写端点入参。
type CreateReq struct {
	ProjectID string ` + "`form:\"projectId\"`" + `
	Name      string ` + "`form:\"name\"`" + `
	Code      string ` + "`form:\"code\"`" + `
	Sort      int    ` + "`form:\"sort\"`" + `
}

// Validate 只做基础校验（编译期防拼写的字段指针守卫）；业务规则归 service。
func (r *CreateReq) Validate() error {
	return validate.Check(
		validate.RequireString(&r.ProjectID, __NAME__enums.Err(__NAME__enums.ErrProjRequired)),
		validate.RequireString(&r.Name, __NAME__enums.Err(__NAME__enums.ErrNameRequired)),
	)
}

// UpdateReq 是编辑写端点入参。
type UpdateReq struct {
	ProjectID string ` + "`form:\"projectId\"`" + `
	ID        string ` + "`form:\"id\"`" + `
	Name      string ` + "`form:\"name\"`" + `
	Code      string ` + "`form:\"code\"`" + `
	Sort      int    ` + "`form:\"sort\"`" + `
}

func (r *UpdateReq) Validate() error {
	return validate.Check(
		validate.RequireString(&r.ID, __NAME__enums.Err(__NAME__enums.ErrProjRequired)),
		validate.RequireString(&r.ProjectID, __NAME__enums.Err(__NAME__enums.ErrProjRequired)),
		validate.RequireString(&r.Name, __NAME__enums.Err(__NAME__enums.ErrNameRequired)),
	)
}

// DeleteReq 是删除写端点入参。
type DeleteReq struct {
	ProjectID string ` + "`form:\"projectId\"`" + `
	ID        string ` + "`form:\"id\"`" + `
}

func (r *DeleteReq) Validate() error {
	return validate.Check(
		validate.RequireString(&r.ID, __NAME__enums.Err(__NAME__enums.ErrProjRequired)),
		validate.RequireString(&r.ProjectID, __NAME__enums.Err(__NAME__enums.ErrProjRequired)),
	)
}
`

const dtoRespTpl = `package __NAME__dto

import "go_wp/pkg/pagination"

// ProjectOptionResp 是工程下拉项（标签由模板渲染，不预取词）。
type ProjectOptionResp struct {
	ID   string
	Name string
}

// RowResp 是列表与表单共用的一行事实。
type RowResp struct {
	ID   string
	Code string
	Name string
	Sort int
}

// ItemBasic 是供跨模块批量取数与计算使用的轻量基础投影。
type ItemBasic struct {
	ID   string
	Code string
	Name string
	Sort int
}

// PageResp 是列表页渲染数据；内嵌 Result 自动满足 pkg/view.PageList。
type PageResp struct {
	Projects        []ProjectOptionResp
	SelectedProject string
	ReqPath         string ` + "`view:\"req_path\"`" + `

	pagination.Result[*RowResp]
}

// FormResp 是新建 / 编辑抽屉片段的渲染数据。
type FormResp struct {
	Projects        []ProjectOptionResp
	SelectedProject string
	IsEdit          bool
	Row             *RowResp
}
`

const enumsTpl = `package __NAME__enums

import (
	"net/http"

	"go_wp/pkg/facing"
)

const (
	ErrProjRequired = "Err__Name__Proj"
	ErrNameRequired    = "Err__Name__Req"
	ErrNotFound        = "Err__Name__None"
	ErrParam           = "Err__Name__Bad"
)

var statusByKey = map[string]int{
	ErrProjRequired: http.StatusBadRequest,
	ErrNameRequired:    http.StatusBadRequest,
	ErrNotFound:        http.StatusNotFound,
	ErrParam:           http.StatusBadRequest,
}

// Err 返回业务错误事实（key + 文案归词库，这里不抄中文）。
func Err(key string) error { return facing.New(key) }

// WithStatus 返回带真实状态码的业务错误事实。
func WithStatus(key string) error {
	return facing.WithStatus(facing.New(key), statusByKey[key])
}
`

const modelTpl = `package __NAME__model

import (
	"context"
	"slices"
	"time"

	"gorm.io/gorm"

	"go_wp/pkg/rls"
)

// maxAllBasicLimit 是 ListAllBasic 的硬安全上限，防大表无界全量拉取。
const maxAllBasicLimit = 2000

// Table 是本模块唯一的表名。
const Table = "__NAME___items"

// Item 是 __NAME___items 的一行；model 不声明列型（结构以 schema 为唯一来源）。
type Item struct {
	ID        string     ` + "`gorm:\"column:id;primaryKey\"`" + `
	ProjectID string     ` + "`gorm:\"column:project_id;not null\"`" + `
	Code      string     ` + "`gorm:\"column:code;not null\"`" + `
	Name      string     ` + "`gorm:\"column:name;not null\"`" + `
	Sort      int        ` + "`gorm:\"column:sort;not null\"`" + `
	CreatedAt time.Time  ` + "`gorm:\"column:create_time;not null\"`" + `
	UpdatedAt time.Time  ` + "`gorm:\"column:update_time;not null\"`" + `
	DeletedAt *time.Time ` + "`gorm:\"column:deleted_at\"`" + `
}

func (Item) TableName() string { return Table }

// Model 是本模块表的访问单元。
type Model struct{ db *gorm.DB }

func NewModel(db *gorm.DB) *Model { return &Model{db: db} }

func (m *Model) List(ctx context.Context, projectID, keyword string, limit, offset int) (list []*Item, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Model(&Item{}).Where("deleted_at IS NULL")
		if keyword != "" {
			q = q.Where("name ILIKE ?", "%"+keyword+"%")
		}
		return q.Order("sort ASC, create_time DESC").Limit(limit).Offset(offset).Find(&list).Error
	})
	return list, err
}

func (m *Model) Count(ctx context.Context, projectID, keyword string) (n int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		q := tx.Model(&Item{}).Where("deleted_at IS NULL")
		if keyword != "" {
			q = q.Where("name ILIKE ?", "%"+keyword+"%")
		}
		return q.Count(&n).Error
	})
	return n, err
}

func (m *Model) Get(ctx context.Context, projectID, id string) (row *Item, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		var got Item
		res := tx.Where("id = ? AND deleted_at IS NULL", id).Limit(1).Find(&got)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return nil
		}
		row = &got
		return nil
	})
	return row, err
}

func (m *Model) GetBasic(ctx context.Context, projectID, id string) (row *Item, err error) {
	return m.Get(ctx, projectID, id)
}

func (m *Model) ByIDs(ctx context.Context, projectID string, ids []string) (list []*Item, err error) {
	if len(ids) == 0 {
		return nil, nil
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&Item{}).
			Select("id, project_id, code, name, sort").
			Where("id IN ? AND deleted_at IS NULL", ids).
			Order("sort ASC, id ASC").
			Find(&list).Error
	})
	return list, err
}

func (m *Model) ListAllBasic(ctx context.Context, projectID string, limit int) (list []*Item, err error) {
	if limit <= 0 || limit > maxAllBasicLimit {
		limit = maxAllBasicLimit
	}
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		return tx.Model(&Item{}).
			Select("id, project_id, code, name, sort").
			Where("deleted_at IS NULL").
			Order("sort ASC, id ASC").
			Limit(limit).
			Find(&list).Error
	})
	return list, err
}

// CreateTx 在调用方传入的事务内创建单条记录（不自开事务）。
func (m *Model) CreateTx(ctx context.Context, tx *gorm.DB, row *Item) error {
	return tx.WithContext(ctx).Create(row).Error
}

// CreateBatchTx 在调用方传入的事务内批量创建记录（不自开事务）。
func (m *Model) CreateBatchTx(ctx context.Context, tx *gorm.DB, rows []*Item) error {
	if len(rows) == 0 {
		return nil
	}
	return tx.WithContext(ctx).Create(&rows).Error
}

// PatchTx 在调用方传入的事务内按主键部分更新记录（不自开事务）。
func (m *Model) PatchTx(ctx context.Context, tx *gorm.DB, row *Item) (int64, error) {
	res := tx.WithContext(ctx).Model(&Item{}).
		Where("id = ? AND deleted_at IS NULL", row.ID).
		Updates(map[string]any{
			"code": row.Code, "name": row.Name, "sort": row.Sort, "update_time": row.UpdatedAt,
		})
	return res.RowsAffected, res.Error
}

// DeleteTx 在调用方传入的事务内软删除单条记录（不自开事务）。
func (m *Model) DeleteTx(ctx context.Context, tx *gorm.DB, id string, at time.Time) (int64, error) {
	res := tx.WithContext(ctx).Model(&Item{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Updates(map[string]any{"deleted_at": at, "update_time": at})
	return res.RowsAffected, res.Error
}

// DeleteBatchTx 在调用方传入的事务内批量软删除（排序去重防死锁，不自开事务）。
func (m *Model) DeleteBatchTx(ctx context.Context, tx *gorm.DB, ids []string, at time.Time) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	sorted := slices.Clone(ids)
	slices.Sort(sorted)
	sorted = slices.Compact(sorted)
	res := tx.WithContext(ctx).Model(&Item{}).
		Where("id IN ? AND deleted_at IS NULL", sorted).
		Updates(map[string]any{"deleted_at": at, "update_time": at})
	return res.RowsAffected, res.Error
}

func (m *Model) Create(ctx context.Context, row *Item) error {
	return rls.InProjectScope(ctx, m.db, row.ProjectID, func(tx *gorm.DB) error {
		return m.CreateTx(ctx, tx, row)
	})
}

func (m *Model) Update(ctx context.Context, projectID string, row *Item) (n int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		n, err = m.PatchTx(ctx, tx, row)
		return err
	})
	return n, err
}

func (m *Model) Delete(ctx context.Context, projectID, id string, at time.Time) (n int64, err error) {
	err = rls.InProjectScope(ctx, m.db, projectID, func(tx *gorm.DB) error {
		n, err = m.DeleteTx(ctx, tx, id, at)
		return err
	})
	return n, err
}
`

const serviceTpl = `package __NAME__service

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	__NAME__contract "go_wp/internal/module/__NAME__/contract"
	__NAME__dto "go_wp/internal/module/__NAME__/dto"
	__NAME__enums "go_wp/internal/module/__NAME__/enums"
	__NAME__model "go_wp/internal/module/__NAME__/model"
	"go_wp/pkg/pagination"
)

const defaultLimit = 20

// Service 承载 __NAME__ 模块的业务规则；不持有 *gorm.DB（数据库句柄在 model 内）。
type Service struct{ m *__NAME__model.Model }

func NewService(db *gorm.DB) *Service { return &Service{m: __NAME__model.NewModel(db)} }

var _ __NAME__contract.Service = (*Service)(nil)

func (s *Service) List(ctx context.Context, projectID, keyword string, page, limit int) (*__NAME__dto.PageResp, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, __NAME__enums.WithStatus(__NAME__enums.ErrProjRequired)
	}
	if limit <= 0 {
		limit = defaultLimit
	}
	total, err := s.m.Count(ctx, projectID, keyword)
	if err != nil {
		return nil, err
	}
	page = pagination.ClampPage(page, limit, total)
	rows, err := s.m.List(ctx, projectID, keyword, limit, pagination.PageOffset(page, limit))
	if err != nil {
		return nil, err
	}
	items := make([]*__NAME__dto.RowResp, 0, len(rows))
	for _, row := range rows {
		items = append(items, rowOf(row))
	}
	return &__NAME__dto.PageResp{
		Result: pagination.Result[*__NAME__dto.RowResp]{
			Items: items, Total: total, Page: page, Limit: limit,
		},
	}, nil
}

func (s *Service) Get(ctx context.Context, projectID, id string) (*__NAME__dto.RowResp, error) {
	row, err := s.m.Get(ctx, projectID, id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, __NAME__enums.WithStatus(__NAME__enums.ErrNotFound)
	}
	return rowOf(row), nil
}

func (s *Service) GetBasic(ctx context.Context, projectID, id string) (*__NAME__dto.ItemBasic, error) {
	row, err := s.m.GetBasic(ctx, projectID, id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, __NAME__enums.WithStatus(__NAME__enums.ErrNotFound)
	}
	return basicOf(row), nil
}

func (s *Service) ByIDs(ctx context.Context, projectID string, ids []string) (map[string]*__NAME__dto.ItemBasic, error) {
	rows, err := s.m.ByIDs(ctx, projectID, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]*__NAME__dto.ItemBasic, len(rows))
	for _, row := range rows {
		if row != nil {
			out[row.ID] = basicOf(row)
		}
	}
	return out, nil
}

func (s *Service) ListAllBasic(ctx context.Context, projectID string, limit int) ([]*__NAME__dto.ItemBasic, error) {
	rows, err := s.m.ListAllBasic(ctx, projectID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]*__NAME__dto.ItemBasic, 0, len(rows))
	for _, row := range rows {
		if row != nil {
			out = append(out, basicOf(row))
		}
	}
	return out, nil
}

func (s *Service) Create(ctx context.Context, req *__NAME__dto.CreateReq) (*__NAME__dto.RowResp, error) {
	now := time.Now()
	row := &__NAME__model.Item{
		ID: uuid.NewString(), ProjectID: req.ProjectID,
		Code: strings.TrimSpace(req.Code), Name: strings.TrimSpace(req.Name), Sort: req.Sort,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := s.m.Create(ctx, row); err != nil {
		return nil, err
	}
	return rowOf(row), nil
}

func (s *Service) Update(ctx context.Context, req *__NAME__dto.UpdateReq) (*__NAME__dto.RowResp, error) {
	n, err := s.m.Update(ctx, req.ProjectID, &__NAME__model.Item{
		ID: req.ID, Code: strings.TrimSpace(req.Code), Name: strings.TrimSpace(req.Name),
		Sort: req.Sort, UpdatedAt: time.Now(),
	})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, __NAME__enums.WithStatus(__NAME__enums.ErrNotFound)
	}
	return s.Get(ctx, req.ProjectID, req.ID)
}

func (s *Service) Delete(ctx context.Context, req *__NAME__dto.DeleteReq) error {
	n, err := s.m.Delete(ctx, req.ProjectID, req.ID, time.Now())
	if err != nil {
		return err
	}
	if n == 0 {
		return __NAME__enums.WithStatus(__NAME__enums.ErrNotFound)
	}
	return nil
}

func rowOf(row *__NAME__model.Item) *__NAME__dto.RowResp {
	if row == nil {
		return nil
	}
	return &__NAME__dto.RowResp{ID: row.ID, Code: row.Code, Name: row.Name, Sort: row.Sort}
}

func basicOf(row *__NAME__model.Item) *__NAME__dto.ItemBasic {
	if row == nil {
		return nil
	}
	return &__NAME__dto.ItemBasic{ID: row.ID, Code: row.Code, Name: row.Name, Sort: row.Sort}
}
`

const routerTpl = `package __NAME__http

import (
	"go_wp/pkg/web"
	__NAME__service "go_wp/internal/module/__NAME__/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/lifecycle"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/modulekit"
	"go_wp/pkg/platform"
)

// __Name__Deps 是 __NAME__ 模块的构造与挂载依赖。
type __Name__Deps struct {
	Platform *platform.Platform
	Projects projectcontract.ProjectReader
}

// __Name__Module 是 __NAME__ 模块的装配结果。
type __Name__Module struct {
	Service *__NAME__service.Service

	platform *platform.Platform
	projects projectcontract.ProjectReader
}

// New__Name__Module 构造 __NAME__ 服务。
func New__Name__Module(d __Name__Deps) *__Name__Module {
	return &__Name__Module{Service: __NAME__service.NewService(d.Platform.DB), platform: d.Platform, projects: d.Projects}
}

// Link 接晚接端口；本骨架没有跨模块端口，保留空实现供真实依赖落位。
func (m *__Name__Module) Link(d __Name__Deps) { _ = d }

// Setup 是 __NAME__ 模块唯一入口：后台页面与写端点在这里一次挂完。
func (m *__Name__Module) Setup() {
	if m == nil || m.Service == nil || m.platform == nil {
		return
	}
	setup__Name__Pages(m.platform.AdminPages, NewHandle(m.Service, m.projects))
}

// Tasks 返回后台循环；本骨架没有周期任务。
func (m *__Name__Module) Tasks() []lifecycle.BackgroundTask { return nil }

func setup__Name__Pages(pages *web.Router, h *Handle) {
	if pages == nil {
		return
	}
	g := pages.Group("/__NAME__").Scene("__NAME__")
	g.Page().GET("", mw.PageAuthz("/admin/__NAME__"), h.ListPage).Name("admin.__NAME__.index")
	g.Fragment().GET("/form", mw.PageAuthz("/admin/__NAME__"), h.FormFragment).Name("admin.__NAME__.form")
	g.Fragment().POST("/create", mw.CasbinMiddlewareForPath("/admin/__NAME__/create"), h.Create).Name("admin.__NAME__.create")
	g.Fragment().POST("/update", mw.CasbinMiddlewareForPath("/admin/__NAME__/update"), h.Update).Name("admin.__NAME__.update")
	g.Fragment().POST("/delete", mw.CasbinMiddlewareForPath("/admin/__NAME__/delete"), h.Delete).Name("admin.__NAME__.delete")
}

// Manifest 是模块的自包含声明（T38）：拥有的表与词条分片文件名。
func Manifest() modulekit.Manifest {
	return modulekit.Manifest{
		Name:       "__NAME__",
		Tables:     []string{"__NAME___items"},
		I18nShards: []string{"__NAME__"},
	}
}

// ModuleManifest 让模块满足 modulekit.Provider；组合根按显式清单消费。
func (m *__Name__Module) ModuleManifest() modulekit.Manifest { return Manifest() }
`

const handleTpl = `package __NAME__http

import (
	"context"

	"go_wp/pkg/web"
	__NAME__contract "go_wp/internal/module/__NAME__/contract"
	__NAME__dto "go_wp/internal/module/__NAME__/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/pagination"
)

const (
	// __Name__ListTemplate 是列表页模板。
	__Name__ListTemplate = "admin/__NAME__/__NAME___list.html"
	// __Name__FormTemplate 是新建 / 编辑抽屉片段模板。
	__Name__FormTemplate = "admin/__NAME__/drawers/__NAME___form.html"
)

// Handle 是 __NAME__ 后台页面与写端点的控制器。
type Handle struct {
	svc      __NAME__contract.Service
	projects projectcontract.ProjectLister
}

func NewHandle(svc __NAME__contract.Service, projects projectcontract.ProjectLister) *Handle {
	return &Handle{svc: svc, projects: projects}
}

// ListPage 渲染列表页。
func (h *Handle) ListPage(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[__NAME__dto.ListReq](c)
	if err != nil {
		return nil, err
	}
	view, err := h.listView(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return c.View(__Name__ListTemplate, view), nil
}

// FormFragment 渲染新建 / 编辑抽屉片段。
func (h *Handle) FormFragment(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[__NAME__dto.FormQuery](c)
	if err != nil {
		return nil, err
	}
	view, err := h.formView(c.Request().Context(), req)
	if err != nil {
		return nil, err
	}
	return c.Fragment(__Name__FormTemplate, view), nil
}

// Create 处理新建写请求（HTML 片段）。
func (h *Handle) Create(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[__NAME__dto.CreateReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.Create(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// Update 处理编辑写请求（HTML 片段）。
func (h *Handle) Update(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[__NAME__dto.UpdateReq](c)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.Update(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// Delete 处理删除写请求（HTML 片段）。
func (h *Handle) Delete(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[__NAME__dto.DeleteReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.Delete(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func (h *Handle) listView(ctx context.Context, req *__NAME__dto.ListReq) (*__NAME__dto.PageResp, error) {
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	selected := projectcontract.PickSelected(req.ProjectID, projects)
	page, limit := pagination.ParsePageParams(req.Page, req.Limit)
	view, err := h.svc.List(ctx, selected, req.Keyword, page, limit)
	if err != nil {
		return nil, err
	}
	view.Projects = projectOptionsOf(projects)
	view.SelectedProject = selected
	return view, nil
}

func (h *Handle) formView(ctx context.Context, req *__NAME__dto.FormQuery) (*__NAME__dto.FormResp, error) {
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	selected := projectcontract.PickSelected(req.ProjectID, projects)
	view := &__NAME__dto.FormResp{
		Projects: projectOptionsOf(projects), SelectedProject: selected,
		IsEdit: req.ID != "",
	}
	if req.ID != "" {
		row, err := h.svc.Get(ctx, selected, req.ID)
		if err != nil {
			return nil, err
		}
		view.Row = row
	}
	return view, nil
}

func projectOptionsOf(projects []projectcontract.ProjectResp) []__NAME__dto.ProjectOptionResp {
	out := make([]__NAME__dto.ProjectOptionResp, 0, len(projects))
	for _, p := range projects {
		out = append(out, __NAME__dto.ProjectOptionResp{ID: p.ID, Name: p.Name})
	}
	return out
}
`

const listTpl = `{* admin/__NAME__/__NAME___list.html — __NAME__ 列表页（T37 标准部件）。 *}
{{extends "../layout.html"}}
{{import "../partials/list_shell.html"}}
{{block pageTitle()}}{{ t("__NAME__Title", "__DISPLAY__") }}{{end}}
{{block topbarTitle()}}{{ t("__NAME__Title", "__DISPLAY__") }}{{end}}
{{block body()}}
{{selectedProject := .SelectedProject}}
<div class="stack">
    {{yield listCardOpen(title=t("__NAME__Title", "__DISPLAY__"))}}
        <button type="button" class="btn btn-sm btn-primary"
                data-drawer-open data-drawer-size="wide"
                hx-get="/admin/__NAME__/form?projectId={{selectedProject}}"
                hx-target="#admin-drawer-body" hx-swap="innerHTML"
                data-drawer-title="{{ t("__NAME__New", "新建") }}">＋ {{ t("__NAME__New", "新建") }}</button>
        {{if len(.Projects) > 1}}
        <form class="page-context" method="get" action="/admin/__NAME__">
            <label class="sr-only" for="__NAME__-project">{{ t("__NAME__Title", "__DISPLAY__") }}</label>
            <select class="form-select" id="__NAME__-project" name="projectId" onchange="this.form.submit()">
                {{range _, p := .Projects}}
                <option value="{{p.ID}}" {{if p.ID == selectedProject}}selected{{end}}>{{p.Name}}</option>
                {{end}}
            </select>
        </form>
        {{end}}
        {{yield listCardTools()}}
    {{yield listCardHeadClose()}}
        <div class="table-wrap table-scroll" tabindex="0">
        <table class="data-table">
            <thead><tr>
                <th>{{ t("__NAME__Name", "名称") }}</th>
                <th>{{ t("__NAME__Code", "短码") }}</th>
                <th>{{ t("__NAME__Sort", "排序") }}</th>
                <th class="col-actions">{{ t("__NAME__Edit", "编辑") }}</th>
            </tr></thead>
            <tbody>
            {{if len(.Items) == 0}}
            <tr><td colspan="4" class="cell-wrap">
                {{emptyState(t("__NAME__Empty", "还没有记录"))}}
            </td></tr>
            {{else}}
            {{range _, r := .Items}}
            <tr>
                <td>{{r.Name}}</td>
                <td><code>{{r.Code}}</code></td>
                <td>{{r.Sort}}</td>
                <td class="col-actions">
                    <button type="button" class="btn btn-sm btn-ghost"
                            data-drawer-open data-drawer-size="wide"
                            hx-get="/admin/__NAME__/form?projectId={{selectedProject}}&amp;id={{r.ID}}"
                            hx-target="#admin-drawer-body" hx-swap="innerHTML"
                            data-drawer-title="{{ t("__NAME__Edit", "编辑") }}">{{ t("__NAME__Edit", "编辑") }}</button>
                    <button data-requires-js hidden type="submit" form="__NAME__-del-{{r.ID}}" class="btn btn-sm btn-danger"
                            data-confirm="{{ t("__NAME__DelAsk", "删除该记录？") }}" data-confirm-danger>{{ t("__NAME__Delete", "删除") }}</button>
                </td>
            </tr>
            {{end}}
            {{end}}
            </tbody>
        </table>
        </div>
        {{pagerBar(.Pagination, .["req_path"])}}
        {{range _, r := .Items}}
        <form data-write id="__NAME__-del-{{r.ID}}" class="hidden-form" method="post" action="/admin/__NAME__/delete"
              hx-post="/admin/__NAME__/delete" hx-target="find [data-write-result]" hx-swap="innerHTML" data-write-reload>
            {{csrfField()}}
            <input type="hidden" name="projectId" value="{{selectedProject}}">
            <input type="hidden" name="id" value="{{r.ID}}">
            <div data-write-result hidden></div>
        </form>
        {{end}}
    {{yield listCardClose()}}
</div>
{{end}}
`

const formTpl = `{* admin/__NAME__/drawers/__NAME___form.html — __NAME__ 新建 / 编辑抽屉片段（T37 标准部件）。 *}
{{import "../../partials/drawer_shell.html"}}
{{import "../../partials/form_field.html"}}
{{action := "/admin/__NAME__/create"}}{{if .IsEdit}}{{action = "/admin/__NAME__/update"}}{{end}}
{{yield drawerOpen(id="__NAME__-form", action=action)}}
    <input type="hidden" name="projectId" value="{{.SelectedProject}}">
    {{if .IsEdit}}<input type="hidden" name="id" value="{{.Row.ID}}">{{end}}
    <div class="form-grid">
        {{yield fieldOpen(id="__NAME__-name", label=t("__NAME__Name", "名称"), required=true)}}
        <input class="form-input" id="__NAME__-name" type="text" name="name" value="{{if .IsEdit}}{{.Row.Name}}{{end}}" required>
        {{yield fieldClose()}}
        {{yield fieldOpen(id="__NAME__-code", label=t("__NAME__Code", "短码"))}}
        <input class="form-input" id="__NAME__-code" type="text" name="code" value="{{if .IsEdit}}{{.Row.Code}}{{end}}" autocomplete="off">
        {{yield fieldClose()}}
        {{yield fieldOpen(id="__NAME__-sort", label=t("__NAME__Sort", "排序"))}}
        <input class="form-input" id="__NAME__-sort" type="number" name="sort" value="{{if .IsEdit}}{{.Row.Sort}}{{else}}0{{end}}" step="1" inputmode="numeric">
        {{yield fieldClose()}}
    </div>
{{yield drawerClose(saveLabel=t("__NAME__Save", "保存"), cancelLabel=t("__NAME__Cancel", "取消"), allowed=true)}}
`

const schemaTpl = `-- table: __NAME___items（make-module 生成；改结构直接改本文件）

-- @phase pre
-- @phase ddl
CREATE TABLE public.__NAME___items (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    code text DEFAULT ''::text NOT NULL,
    name text NOT NULL,
    sort integer DEFAULT 0 NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone
);

ALTER TABLE public.__NAME___items FORCE ROW LEVEL SECURITY;
ALTER TABLE public.__NAME___items ENABLE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.__NAME___items
    USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))
    WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.__NAME___items
    ADD CONSTRAINT __NAME___items_pkey PRIMARY KEY (id);

-- @phase idx
CREATE UNIQUE INDEX uq___NAME___items_project_code ON public.__NAME___items
    USING btree (project_id, upper(code)) WHERE deleted_at IS NULL AND code <> '';
CREATE INDEX idx___NAME___items_project_sort ON public.__NAME___items
    USING btree (project_id, sort);

-- @phase fk
-- @phase comment
-- @phase data
`

const i18nZhJSONTpl = `{
  "module": "__NAME__",
  "lang": "zh-CN",
  "entries": [
    {"key": "Err__Name__Bad", "value": "参数不合法", "scope": "response", "httpCode": 400, "category": "__NAME__", "remark": "internal/module/__NAME__/enums/__NAME___enums.go"},
    {"key": "Err__Name__None", "value": "记录不存在", "scope": "response", "httpCode": 404, "category": "__NAME__", "remark": "internal/module/__NAME__/enums/__NAME___enums.go"},
    {"key": "Err__Name__Proj", "value": "缺少工程", "scope": "response", "httpCode": 400, "category": "__NAME__", "remark": "internal/module/__NAME__/enums/__NAME___enums.go"},
    {"key": "Err__Name__Req", "value": "缺少名称", "scope": "response", "httpCode": 400, "category": "__NAME__", "remark": "internal/module/__NAME__/enums/__NAME___enums.go"},
    {"key": "__NAME__Cancel", "value": "取消", "scope": "admin_ui", "httpCode": 200, "category": "__NAME__", "remark": "internal/templates/admin/__NAME__/drawers/__NAME___form.html"},
    {"key": "__NAME__Code", "value": "短码", "scope": "admin_ui", "httpCode": 200, "category": "__NAME__", "remark": "internal/templates/admin/__NAME__/drawers/__NAME___form.html"},
    {"key": "__NAME__DelAsk", "value": "删除该记录？", "scope": "admin_ui", "httpCode": 200, "category": "__NAME__", "remark": "internal/templates/admin/__NAME__/__NAME___list.html"},
    {"key": "__NAME__Delete", "value": "删除", "scope": "admin_ui", "httpCode": 200, "category": "__NAME__", "remark": "internal/templates/admin/__NAME__/__NAME___list.html"},
    {"key": "__NAME__Edit", "value": "编辑", "scope": "admin_ui", "httpCode": 200, "category": "__NAME__", "remark": "internal/templates/admin/__NAME__/__NAME___list.html"},
    {"key": "__NAME__Empty", "value": "还没有记录", "scope": "admin_ui", "httpCode": 200, "category": "__NAME__", "remark": "internal/templates/admin/__NAME__/__NAME___list.html"},
    {"key": "__NAME__Name", "value": "名称", "scope": "admin_ui", "httpCode": 200, "category": "__NAME__", "remark": "internal/templates/admin/__NAME__/drawers/__NAME___form.html"},
    {"key": "__NAME__New", "value": "新建", "scope": "admin_ui", "httpCode": 200, "category": "__NAME__", "remark": "internal/templates/admin/__NAME__/__NAME___list.html"},
    {"key": "__NAME__Save", "value": "保存", "scope": "admin_ui", "httpCode": 200, "category": "__NAME__", "remark": "internal/templates/admin/__NAME__/drawers/__NAME___form.html"},
    {"key": "__NAME__Sort", "value": "排序", "scope": "admin_ui", "httpCode": 200, "category": "__NAME__", "remark": "internal/templates/admin/__NAME__/drawers/__NAME___form.html"},
    {"key": "__NAME__Title", "value": "__DISPLAY__", "scope": "admin_ui", "httpCode": 200, "category": "__NAME__", "remark": "internal/templates/admin/__NAME__/__NAME___list.html"}
  ]
}
`

const i18nEnJSONTpl = `{
  "module": "__NAME__",
  "lang": "en-US",
  "entries": [
    {"key": "Err__Name__Bad", "value": "Invalid parameter", "scope": "response", "httpCode": 400, "category": "__NAME__", "remark": "internal/module/__NAME__/enums/__NAME___enums.go"},
    {"key": "Err__Name__None", "value": "Record not found", "scope": "response", "httpCode": 404, "category": "__NAME__", "remark": "internal/module/__NAME__/enums/__NAME___enums.go"},
    {"key": "Err__Name__Proj", "value": "Missing project", "scope": "response", "httpCode": 400, "category": "__NAME__", "remark": "internal/module/__NAME__/enums/__NAME___enums.go"},
    {"key": "Err__Name__Req", "value": "Missing name", "scope": "response", "httpCode": 400, "category": "__NAME__", "remark": "internal/module/__NAME__/enums/__NAME___enums.go"},
    {"key": "__NAME__Cancel", "value": "Cancel", "scope": "admin_ui", "httpCode": 200, "category": "__NAME__", "remark": "internal/templates/admin/__NAME__/drawers/__NAME___form.html"},
    {"key": "__NAME__Code", "value": "Code", "scope": "admin_ui", "httpCode": 200, "category": "__NAME__", "remark": "internal/templates/admin/__NAME__/drawers/__NAME___form.html"},
    {"key": "__NAME__DelAsk", "value": "Delete this record?", "scope": "admin_ui", "httpCode": 200, "category": "__NAME__", "remark": "internal/templates/admin/__NAME__/__NAME___list.html"},
    {"key": "__NAME__Delete", "value": "Delete", "scope": "admin_ui", "httpCode": 200, "category": "__NAME__", "remark": "internal/templates/admin/__NAME__/__NAME___list.html"},
    {"key": "__NAME__Edit", "value": "Edit", "scope": "admin_ui", "httpCode": 200, "category": "__NAME__", "remark": "internal/templates/admin/__NAME__/__NAME___list.html"},
    {"key": "__NAME__Empty", "value": "No records yet", "scope": "admin_ui", "httpCode": 200, "category": "__NAME__", "remark": "internal/templates/admin/__NAME__/__NAME___list.html"},
    {"key": "__NAME__Name", "value": "Name", "scope": "admin_ui", "httpCode": 200, "category": "__NAME__", "remark": "internal/templates/admin/__NAME__/drawers/__NAME___form.html"},
    {"key": "__NAME__New", "value": "New", "scope": "admin_ui", "httpCode": 200, "category": "__NAME__", "remark": "internal/templates/admin/__NAME__/__NAME___list.html"},
    {"key": "__NAME__Save", "value": "Save", "scope": "admin_ui", "httpCode": 200, "category": "__NAME__", "remark": "internal/templates/admin/__NAME__/drawers/__NAME___form.html"},
    {"key": "__NAME__Sort", "value": "Sort", "scope": "admin_ui", "httpCode": 200, "category": "__NAME__", "remark": "internal/templates/admin/__NAME__/drawers/__NAME___form.html"},
    {"key": "__NAME__Title", "value": "__Name__", "scope": "admin_ui", "httpCode": 200, "category": "__NAME__", "remark": "internal/templates/admin/__NAME__/__NAME___list.html"}
  ]
}
`

const rlsTestTpl = `package __NAME__test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	__NAME__dto "go_wp/internal/module/__NAME__/dto"
	__NAME__enums "go_wp/internal/module/__NAME__/enums"
	__NAME__service "go_wp/internal/module/__NAME__/service"
	"go_wp/pkg/rls"
	"go_wp/public/test/support"
)

// newNonSuperFixture 建立独立非超级角色并切换至该角色，确保 RLS 策略真实生效。
// 跳过仅发生在本地 PG 不可用时；设置 GOWP_REQUIRE_PG=1 会把跳过转为失败。
func newNonSuperFixture(t *testing.T) (*gorm.DB, *__NAME__service.Service, string, string) {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)

	var buf [6]byte
	if _, err := rand.Read(buf[:]); err != nil {
		t.Fatalf("生成随机后缀失败: %v", err)
	}
	role := "rls___NAME___" + hex.EncodeToString(buf[:])
	if err := db.Exec("CREATE ROLE " + role + " NOLOGIN").Error; err != nil {
		t.Fatalf("创建非超级角色失败: %v", err)
	}
	if err := db.Exec("GRANT USAGE ON SCHEMA public, ext_shared TO " + role).Error; err != nil {
		t.Fatalf("授予 schema USAGE 失败: %v", err)
	}
	if err := db.Exec("GRANT SELECT, INSERT, UPDATE, DELETE ON public.__NAME___items, public.projects TO " + role).Error; err != nil {
		t.Fatalf("授予表 DML 权限失败: %v", err)
	}

	pA, pB := uuid.NewString(), uuid.NewString()
	for id, name := range map[string]string{pA: "工程 A", pB: "工程 B"} {
		if err := db.Exec("INSERT INTO projects (id, name, settings, create_time, update_time) VALUES (?, ?, '{}'::jsonb, NOW(), NOW())", id, name).Error; err != nil {
			t.Fatalf("写入测试工程失败: %v", err)
		}
	}

	if err := db.Exec("SET ROLE " + role).Error; err != nil {
		t.Fatalf("切换到非超级角色失败: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Exec("RESET ROLE").Error
		_ = db.Exec("DROP OWNED BY " + role).Error
		_ = db.Exec("DROP ROLE IF EXISTS " + role).Error
	})

	bypass, err := rls.BypassedRole(context.Background(), db)
	if err != nil {
		t.Fatalf("检查角色 RLS 属性失败: %v", err)
	}
	if bypass {
		t.Fatalf("角色 %s 可绕过 RLS，隔离测试失效", role)
	}
	return db, __NAME__service.NewService(db), pA, pB
}

func TestRLS___Name___ProjectIsolation(t *testing.T) {
	db, svc, pA, pB := newNonSuperFixture(t)
	ctx := context.Background()

	// 1. A 工程正常创建、读取与列表。
	created, err := svc.Create(ctx, &__NAME__dto.CreateReq{
		ProjectID: pA,
		Name:      "A-item",
		Code:      "CODEA",
		Sort:      1,
	})
	if err != nil {
		t.Fatalf("工程 A 创建失败: %v", err)
	}
	gotA, err := svc.Get(ctx, pA, created.ID)
	if err != nil || gotA.ID != created.ID {
		t.Fatalf("工程 A 读取自身记录失败: got=%+v err=%v", gotA, err)
	}

	// 2. B 工程不可跨读、跨改、跨删 A 的记录。
	if _, err := svc.Get(ctx, pB, created.ID); err == nil {
		t.Fatalf("工程 B 不应读到工程 A 的记录")
	}
	if _, err := svc.Update(ctx, &__NAME__dto.UpdateReq{
		ProjectID: pB,
		ID:        created.ID,
		Name:      "hacked",
		Code:      "HACK",
	}); err == nil {
		t.Fatalf("工程 B 不应修改工程 A 的记录")
	}
	if err := svc.Delete(ctx, &__NAME__dto.DeleteReq{ProjectID: pB, ID: created.ID}); err == nil {
		t.Fatalf("工程 B 不应删除工程 A 的记录")
	}
	listB, err := svc.List(ctx, pB, "", 1, 20)
	if err != nil || listB.Total != 0 {
		t.Fatalf("工程 B 列表应为空: total=%d err=%v", listB.Total, err)
	}

	// 3. 无工程作用域直接查询必须 fail-closed（返回 0 行）。
	var leaked int64
	if err := db.Raw("SELECT count(*) FROM public.__NAME___items").Scan(&leaked).Error; err != nil {
		t.Fatalf("无 scope 探测查询失败: %v", err)
	}
	if leaked != 0 {
		t.Fatalf("无 scope 查询不应返回其他工程记录，实际=%d", leaked)
	}

	// 4. 空工程参数按契约拒绝。
	if _, err := svc.List(ctx, "", "", 1, 20); err == nil || !strings.Contains(err.Error(), __NAME__enums.ErrProjRequired) {
		t.Fatalf("空 projectId 应返回 %s，实际 err=%v", __NAME__enums.ErrProjRequired, err)
	}
	_ = fmt.Sprint(created.ID)
}
`
