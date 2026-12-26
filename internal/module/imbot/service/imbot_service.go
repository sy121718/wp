package imbotservice

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	admincontract "go_wp/internal/module/admin/contract"
	aicontract "go_wp/internal/module/ai/contract"
	analyticscontract "go_wp/internal/module/analytics/contract"
	imbotcontract "go_wp/internal/module/imbot/contract"
	imbotdto "go_wp/internal/module/imbot/dto"
	imbotenums "go_wp/internal/module/imbot/enums"
	imbotmodel "go_wp/internal/module/imbot/model"
	inventorycontract "go_wp/internal/module/inventory/contract"
	ordercontract "go_wp/internal/module/order/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/clock"
	"go_wp/pkg/crypto"
	"go_wp/pkg/im"
	"go_wp/pkg/pagination"
	"go_wp/pkg/rls"
	"go_wp/pkg/schedule"
	"go_wp/pkg/utils"
)

var _ imbotcontract.Service = (*Service)(nil)

func validateUUIDParam(raw string) error {
	if _, err := uuid.Parse(strings.TrimSpace(raw)); err != nil {
		return imbotenums.Err(imbotenums.ErrImBadParam)
	}
	return nil
}

func mapRLSErr(err error) error {
	if errors.Is(err, rls.ErrInvalidProjectID) {
		return imbotenums.Err(imbotenums.ErrImBadParam)
	}
	return err
}

type botStore interface {
	InTx(ctx context.Context, fn func(tx *gorm.DB) error) error
	List(ctx context.Context) ([]*imbotmodel.BotEntity, error)
	ListEnabled(ctx context.Context) ([]*imbotmodel.BotEntity, error)
	Get(ctx context.Context, id string) (*imbotmodel.BotEntity, error)
	GetTx(ctx context.Context, tx *gorm.DB, id string) (*imbotmodel.BotEntity, error)
	ExistsNameTx(ctx context.Context, tx *gorm.DB, name, excludeID string) (bool, error)
	CreateTx(ctx context.Context, tx *gorm.DB, e *imbotmodel.BotEntity) error
	UpdateTx(ctx context.Context, tx *gorm.DB, e *imbotmodel.BotEntity) (int64, error)
	UpdateStatusTx(ctx context.Context, tx *gorm.DB, id string, status int, updatedAt time.Time) (int64, error)
	SoftDeleteTx(ctx context.Context, tx *gorm.DB, id string, deletedAt time.Time) (int64, error)
}

type reportStore interface {
	InProjectTx(ctx context.Context, projectID string, fn func(tx *gorm.DB) error) error
	List(ctx context.Context, projectID string) ([]*imbotmodel.ReportJobEntity, error)
	ListEnabled(ctx context.Context, projectID string) ([]*imbotmodel.ReportJobEntity, error)
	Get(ctx context.Context, projectID, id string) (*imbotmodel.ReportJobEntity, error)
	GetTx(ctx context.Context, tx *gorm.DB, projectID, id string) (*imbotmodel.ReportJobEntity, error)
	ExistsActiveByBot(ctx context.Context, projectID, botID string) (bool, error)
	CreateTx(ctx context.Context, tx *gorm.DB, e *imbotmodel.ReportJobEntity) error
	UpdateTx(ctx context.Context, tx *gorm.DB, e *imbotmodel.ReportJobEntity) (int64, error)
	SoftDeleteTx(ctx context.Context, tx *gorm.DB, projectID, id string, deletedAt time.Time) (int64, error)
	MarkRunResultTx(ctx context.Context, tx *gorm.DB, projectID, id string, runAt time.Time, status, errMsg string) error
}

type logStore interface {
	Create(ctx context.Context, e *imbotmodel.DeliveryLogEntity) error
	ListPage(ctx context.Context, projectID string, offset, limit int) ([]*imbotmodel.DeliveryLogEntity, int64, error)
}

type bindingStore interface {
	InTx(ctx context.Context, fn func(tx *gorm.DB) error) error
	List(ctx context.Context) ([]*imbotmodel.AdminBindingEntity, error)
	ListByAdmin(ctx context.Context, adminUserID uint64) ([]*imbotmodel.AdminBindingEntity, error)
	GetByID(ctx context.Context, id int64) (*imbotmodel.AdminBindingEntity, error)
	GetByExternal(ctx context.Context, botID, externalUserID string) (*imbotmodel.AdminBindingEntity, error)
	GetByExternalAnyTx(ctx context.Context, tx *gorm.DB, botID, externalUserID string) (*imbotmodel.AdminBindingEntity, error)
	Upsert(ctx context.Context, e *imbotmodel.AdminBindingEntity) error
	UpsertTx(ctx context.Context, tx *gorm.DB, e *imbotmodel.AdminBindingEntity) error
	DeleteByID(ctx context.Context, id int64) (int64, error)
	DeleteByBotTx(ctx context.Context, tx *gorm.DB, botID string) (int64, error)
}

// SecondaryInboundHandler 允许下游模块（如客服桥接）优先消费入站事件；返回 true 表示已消费。
type SecondaryInboundHandler func(ctx context.Context, botID string, ev im.InboundEvent) (handled bool, err error)

// ServiceDeps 是构造 imbot Service 的全部依赖。
type ServiceDeps struct {
	DB            *gorm.DB
	CipherSecret  string
	Projects      projectcontract.ProjectReader
	AI            aicontract.AIService
	Assistant     aicontract.AssistantPort
	Admins        admincontract.AdminBasicReader
	AdminStates   admincontract.AdminStatusReader
	Traffic       analyticscontract.TrafficReader
	Orders        ordercontract.OrderRangeSummaryReader
	Inventory     inventorycontract.OverviewStatsReader
	DriverFactory func(im.DriverConfig) (im.Driver, error)
}

// Service 承担 IM 机器人配置、长连接运行态、数据汇报与投递审计业务。
type Service struct {
	bots     botStore
	reports  reportStore
	logs     logStore
	bindings bindingStore

	cipherSecret string
	projects     projectcontract.ProjectReader
	ai           aicontract.AIService
	assistant    aicontract.AssistantPort
	admins       admincontract.AdminBasicReader
	adminStates  admincontract.AdminStatusReader
	traffic      analyticscontract.TrafficReader
	orders       ordercontract.OrderRangeSummaryReader
	inventory    inventorycontract.OverviewStatsReader

	driverFactory func(im.DriverConfig) (im.Driver, error)
	locker        schedule.Locker

	rtMu          sync.RWMutex
	rtCtx         context.Context
	managed       map[string]*managedBot
	botOpMu       sync.Mutex
	botLocks      map[string]*sync.Mutex
	inFn          func(ctx context.Context, botID string, ev im.InboundEvent) error
	secondaryInFn SecondaryInboundHandler
	dedup         *im.DedupCache
	bindMu        sync.Mutex
	bindCodes     map[string]bindCodeEntry
	sessMu        sync.Mutex
	sessionEpochs map[string]int
	shortMu       sync.Mutex
	shortActions  map[string]shortActionEntry
}

// NewService 在模块内组合 Model 并构造 imbot Service。
func NewService(d ServiceDeps) *Service {
	return newServiceWithStores(
		imbotmodel.NewBotModel(d.DB),
		imbotmodel.NewReportJobModel(d.DB),
		imbotmodel.NewDeliveryLogModel(d.DB),
		imbotmodel.NewAdminBindingModel(d.DB),
		d,
	)
}

func newServiceWithStores(bots botStore, reports reportStore, logs logStore, bindings bindingStore, d ServiceDeps) *Service {
	factory := d.DriverFactory
	if factory == nil {
		factory = im.NewDriver
	}
	var locker schedule.Locker
	if d.DB != nil {
		locker = schedule.NewPostgresLocker(d.DB)
	} else {
		locker = schedule.NewMemoryLocker()
	}
	s := &Service{
		bots:          bots,
		reports:       reports,
		logs:          logs,
		bindings:      bindings,
		cipherSecret:  d.CipherSecret,
		projects:      d.Projects,
		ai:            d.AI,
		assistant:     d.Assistant,
		admins:        d.Admins,
		adminStates:   d.AdminStates,
		traffic:       d.Traffic,
		orders:        d.Orders,
		inventory:     d.Inventory,
		driverFactory: factory,
		locker:        locker,
		managed:       make(map[string]*managedBot),
		botLocks:      make(map[string]*sync.Mutex),
		dedup:         im.NewDedupCache(5*time.Minute, 4096),
		bindCodes:     make(map[string]bindCodeEntry),
		sessionEpochs: make(map[string]int),
		shortActions:  make(map[string]shortActionEntry),
	}
	s.inFn = s.handleInboundEvent
	return s
}

// SetSecondaryInboundHandler 挂载次级入站处理器（如四期在线客服桥接）。
func (s *Service) SetSecondaryInboundHandler(fn SecondaryInboundHandler) {
	if s == nil {
		return
	}
	s.rtMu.Lock()
	s.secondaryInFn = fn
	s.rtMu.Unlock()
}

// SetInboundHandler 登记入站消息处理器，供后续管理员指令与客服桥接消费。
func (s *Service) SetInboundHandler(fn func(ctx context.Context, botID string, ev im.InboundEvent) error) {
	if s == nil {
		return
	}
	s.rtMu.Lock()
	s.inFn = fn
	s.rtMu.Unlock()
}

func (s *Service) ListBots(ctx context.Context) ([]imbotdto.BotResp, error) {
	rows, err := s.bots.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]imbotdto.BotResp, 0, len(rows))
	for _, r := range rows {
		out = append(out, s.toBotResp(r))
	}
	return out, nil
}

func (s *Service) GetBot(ctx context.Context, id string) (*imbotdto.BotResp, error) {
	if err := validateUUIDParam(id); err != nil {
		return nil, err
	}
	row, err := s.bots.Get(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, imbotenums.Err(imbotenums.ErrImNotFound)
		}
		return nil, err
	}
	resp := s.toBotResp(row)
	return &resp, nil
}

func (s *Service) SaveBot(ctx context.Context, req *imbotdto.BotFormReq) (*imbotdto.BotResp, error) {
	if req == nil {
		return nil, imbotenums.Err(imbotenums.ErrImBadParam)
	}
	if err := req.Validate(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(s.cipherSecret) == "" {
		return nil, imbotenums.Err(imbotenums.ErrImCipherNA)
	}
	status := imbotenums.StatusEnabled
	if req.Status == imbotenums.StatusDisabled {
		status = imbotenums.StatusDisabled
	}

	now := clock.Now(ctx)
	var saved *imbotmodel.BotEntity
	err := s.bots.InTx(ctx, func(tx *gorm.DB) error {
		dup, err := s.bots.ExistsNameTx(ctx, tx, req.Name, req.ID)
		if err != nil {
			return err
		}
		if dup {
			return imbotenums.Err(imbotenums.ErrImDupName)
		}
		if req.ID == "" {
			cipher, err := crypto.Encrypt(req.AppSecret, s.cipherSecret)
			if err != nil {
				return err
			}
			saved = &imbotmodel.BotEntity{
				ID:           uuid.NewString(),
				Name:         req.Name,
				Platform:     req.Platform,
				AppID:        req.AppID,
				SecretCipher: cipher,
				BaseURL:      req.BaseURL,
				Status:       status,
				Remark:       req.Remark,
				CreatedAt:    now,
				UpdatedAt:    now,
			}
			return s.bots.CreateTx(ctx, tx, saved)
		}

		cur, err := s.bots.GetTx(ctx, tx, req.ID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return imbotenums.Err(imbotenums.ErrImNotFound)
			}
			return err
		}
		// 更改上游 BaseURL 时禁止静默复用已有密文凭据，防止把旧 AppSecret 发往恶意端点。
		if strings.TrimSpace(req.BaseURL) != strings.TrimSpace(cur.BaseURL) && cur.SecretCipher != "" && strings.TrimSpace(req.AppSecret) == "" {
			return imbotenums.Err(imbotenums.ErrImBadParam)
		}
		cipher := cur.SecretCipher
		if req.AppSecret != "" {
			cipher, err = crypto.Encrypt(req.AppSecret, s.cipherSecret)
			if err != nil {
				return err
			}
		}
		saved = &imbotmodel.BotEntity{
			ID:           cur.ID,
			Name:         req.Name,
			Platform:     req.Platform,
			AppID:        req.AppID,
			SecretCipher: cipher,
			BaseURL:      req.BaseURL,
			Status:       status,
			Remark:       req.Remark,
			CreatedAt:    cur.CreatedAt,
			UpdatedAt:    now,
		}
		n, uerr := s.bots.UpdateTx(ctx, tx, saved)
		if uerr != nil {
			return uerr
		}
		if n == 0 {
			return imbotenums.Err(imbotenums.ErrImNotFound)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	s.ReloadBot(ctx, saved.ID)
	resp := s.toBotResp(saved)
	return &resp, nil
}

func (s *Service) SetBotStatus(ctx context.Context, req *imbotdto.BotStatusReq) error {
	if req == nil {
		return imbotenums.Err(imbotenums.ErrImBadParam)
	}
	if err := req.Validate(); err != nil {
		return err
	}
	now := clock.Now(ctx)
	err := s.bots.InTx(ctx, func(tx *gorm.DB) error {
		n, err := s.bots.UpdateStatusTx(ctx, tx, req.ID, req.Status, now)
		if err != nil {
			return err
		}
		if n == 0 {
			return imbotenums.Err(imbotenums.ErrImNotFound)
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.ReloadBot(ctx, req.ID)
	return nil
}

func (s *Service) DeleteBot(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if err := validateUUIDParam(id); err != nil {
		return err
	}
	// 对齐 im_report_jobs 外键 ON DELETE RESTRICT：软删除前校验所有工程下是否仍存在未删除汇报任务。
	if s.projects != nil && s.reports != nil {
		projects, err := s.projects.List(ctx)
		if err != nil {
			return err
		}
		for _, p := range projects {
			if strings.TrimSpace(p.ID) == "" {
				continue
			}
			inUse, rerr := s.reports.ExistsActiveByBot(ctx, p.ID, id)
			if rerr != nil {
				return mapRLSErr(rerr)
			}
			if inUse {
				return imbotenums.Err(imbotenums.ErrImBotInUse)
			}
		}
	}
	now := clock.Now(ctx)
	err := s.bots.InTx(ctx, func(tx *gorm.DB) error {
		n, err := s.bots.SoftDeleteTx(ctx, tx, id, now)
		if err != nil {
			return err
		}
		if n == 0 {
			return imbotenums.Err(imbotenums.ErrImNotFound)
		}
		// 对齐 im_admin_bindings 外键 ON DELETE CASCADE：软删除机器人时一并清理绑定关系。
		if s.bindings != nil {
			if _, derr := s.bindings.DeleteByBotTx(ctx, tx, id); derr != nil {
				return derr
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.StopBot(id)
	return nil
}

func (s *Service) TestBotSend(ctx context.Context, req *imbotdto.BotTestReq) error {
	if req == nil {
		return imbotenums.Err(imbotenums.ErrImBadParam)
	}
	if err := req.Validate(); err != nil {
		return err
	}
	return s.deliverMessage(ctx, deliveryInput{
		BotID:      req.ID,
		BizType:    imbotenums.BizTypeTest,
		TargetType: req.TargetType,
		TargetID:   req.TargetID,
		Title:      "go_wp IM 测试消息",
		Markdown:   req.Content,
	})
}

func (s *Service) SendAlert(ctx context.Context, req imbotdto.AlertReq) error {
	if strings.TrimSpace(req.BotID) == "" || !imbotenums.ValidTargetType(strings.TrimSpace(req.TargetType)) ||
		strings.TrimSpace(req.TargetID) == "" || strings.TrimSpace(req.Markdown) == "" {
		return imbotenums.Err(imbotenums.ErrImBadParam)
	}
	return s.deliverMessage(ctx, deliveryInput{
		ProjectID:  strings.TrimSpace(req.ProjectID),
		BotID:      strings.TrimSpace(req.BotID),
		BizType:    imbotenums.BizTypeAlert,
		TargetType: strings.TrimSpace(req.TargetType),
		TargetID:   strings.TrimSpace(req.TargetID),
		Title:      strings.TrimSpace(req.Title),
		Markdown:   req.Markdown,
	})
}

func (s *Service) ListDeliveryLogs(ctx context.Context, projectID string, page, limit int) (pagination.Result[*imbotdto.DeliveryLogResp], error) {
	projectID = strings.TrimSpace(projectID)
	if projectID != "" {
		if err := validateUUIDParam(projectID); err != nil {
			return pagination.Result[*imbotdto.DeliveryLogResp]{}, err
		}
	}
	page, limit = pagination.NormalizePageParams(page, limit, 20, 100)
	offset := pagination.PageOffset(page, limit)
	rows, total, err := s.logs.ListPage(ctx, projectID, offset, limit)
	if err != nil {
		return pagination.Result[*imbotdto.DeliveryLogResp]{}, mapRLSErr(err)
	}

	pg := pagination.NewPage(total, page, limit)
	if total > 0 && pg.Page != page {
		rows, _, err = s.logs.ListPage(ctx, projectID, pg.Start-1, limit)
		if err != nil {
			return pagination.Result[*imbotdto.DeliveryLogResp]{}, mapRLSErr(err)
		}
	}
	bots, err := s.bots.List(ctx)
	if err != nil {
		return pagination.Result[*imbotdto.DeliveryLogResp]{}, mapRLSErr(err)
	}
	botNames := make(map[string]string, len(bots))
	for _, b := range bots {
		botNames[b.ID] = b.Name
	}

	items := make([]*imbotdto.DeliveryLogResp, 0, len(rows))
	for _, r := range rows {
		pid := ""
		if r.ProjectID != nil {
			pid = *r.ProjectID
		}
		jid := ""
		if r.JobID != nil {
			jid = *r.JobID
		}
		items = append(items, &imbotdto.DeliveryLogResp{
			ID:            r.ID,
			ProjectID:     pid,
			BotID:         r.BotID,
			BotName:       botNames[r.BotID],
			JobID:         jid,
			BizType:       r.BizType,
			TargetType:    r.TargetType,
			TargetID:      r.TargetID,
			Title:         r.Title,
			Status:        r.Status,
			PlatformMsgID: r.PlatformMsgID,
			ErrorMsg:      r.ErrorMsg,
			CreateTime:    utils.NewJSONTime(r.CreatedAt),
			CreatedAt:     r.CreatedAt,
		})
	}
	return pagination.Result[*imbotdto.DeliveryLogResp]{Items: items, PageFacts: pg}, nil
}

func (s *Service) toBotResp(e *imbotmodel.BotEntity) imbotdto.BotResp {
	snap := s.RuntimeStatus(e.ID)
	state := string(snap.State)
	if state == "" {
		state = string(im.StateDisconnected)
	}
	enabled := e.Status == imbotenums.StatusEnabled
	directory := enabled && (e.Platform == imbotenums.PlatformFeishu || e.Platform == imbotenums.PlatformLark)
	nextStatus := imbotenums.StatusEnabled
	if enabled {
		nextStatus = imbotenums.StatusDisabled
	}
	return imbotdto.BotResp{
		CanTest:       enabled,
		CanInspect:    directory,
		CanBindDirect: directory,
		NextStatus:    nextStatus,
		ID:            e.ID,
		Name:          e.Name,
		Platform:      e.Platform,
		AppID:         e.AppID,
		Configured:    strings.TrimSpace(e.SecretCipher) != "",
		BaseURL:       e.BaseURL,
		Status:        e.Status,
		Remark:        e.Remark,
		ConnState:     state,
		ConnError:     snap.LastError,
		ConnectedAt:   utils.NewJSONTime(snap.ConnectedAt),
		UpdateTime:    utils.NewJSONTime(e.UpdatedAt),
		UpdatedAt:     e.UpdatedAt,
	}
}
