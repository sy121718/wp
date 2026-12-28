package membershipservice

import (
	"context"
	"errors"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	membershipcontract "go_wp/internal/module/membership/contract"
	membershipdto "go_wp/internal/module/membership/dto"
	membershipenums "go_wp/internal/module/membership/enums"
	membershipmodel "go_wp/internal/module/membership/model"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/database"

	"go_wp/pkg/utils"
)

const (
	tierNameMaxLen = 60

	remarkMaxLen = 200

	defaultPageSize = 20

	maxPageSize = 200

	errScene = "membership"
)

// MembershipProjectPort 是会员服务所需的最小工程端口。
type MembershipProjectPort interface {
	projectcontract.ProjectIDs
	Exists(ctx context.Context, id string) (bool, error)
}

type MembershipUsers interface {
	GetBasic(context.Context, uint64) (*usercontract.CustomerBasic, error)
}

type Service struct {
	features projectcontract.FeatureReader
	users    MembershipUsers
	model    *membershipmodel.Model

	projects MembershipProjectPort

	purchases     membershipcontract.PurchaseStatsSource
	contentOrders membershipcontract.ContentSource
	sites         projectcontract.SiteReader
	products      productcontract.BasicProductReader

	// recalcMu / recalcStop 归实例持有日结停止句柄：
	// 重复 Start 返回同一幂等句柄，Stop 只等任务真正退出。
	recalcMu   sync.Mutex
	recalcStop func()
}

// NewService 组合会员模型与跨模块端口。
// 消费额来源是 membership ↔ order 真环的晚接边，由 Link 在订单构造完成后回填。
func NewService(db *gorm.DB, projects MembershipProjectPort, users MembershipUsers) *Service {
	return &Service{model: membershipmodel.NewModel(db), projects: projects, users: users}
}

// LinkDeps 是会员模块的晚接依赖。
type LinkDeps struct {
	Features projectcontract.FeatureReader

	Purchases     membershipcontract.PurchaseStatsSource
	ContentOrders membershipcontract.ContentSource
	Sites         projectcontract.SiteReader
	Products      productcontract.BasicProductReader
}

// Link 接齐会员的消费额来源；由 order 模块入口在订单构造完成后调用。
func (s *Service) Link(d LinkDeps) {
	s.features = d.Features
	s.purchases = d.Purchases
	s.contentOrders = d.ContentOrders
	s.sites = d.Sites
	s.products = d.Products
}

var (
	_ membershipcontract.Reader              = (*Service)(nil)
	_ membershipcontract.Assigner            = (*Service)(nil)
	_ membershipcontract.AssignmentAdminPort = (*Service)(nil)
	_ membershipcontract.TierAdminPort       = (*Service)(nil)
	_ membershipcontract.RecalcPort          = (*Service)(nil)
	_ membershipcontract.MembershipService   = (*Service)(nil)
)

func requireProject(projectID string) error {
	pid := strings.TrimSpace(projectID)
	if pid == "" {
		return membershipenums.Err(membershipenums.ErrProjectRequired)
	}
	if _, err := uuid.Parse(pid); err != nil {
		return membershipenums.Err(membershipenums.ErrInvalidParam)
	}
	return nil
}

func validateSortOrder(sortOrder int) error {
	if sortOrder < math.MinInt32 || sortOrder > math.MaxInt32 {
		return membershipenums.Err(membershipenums.ErrInvalidParam)
	}
	return nil
}

func requireUser(userID uint64) error {
	if userID == 0 {
		return membershipenums.Err(membershipenums.ErrUserRequired)
	}
	return nil
}

func requireTier(tierID int64) error {
	if tierID <= 0 {
		return membershipenums.Err(membershipenums.ErrInvalidParam)
	}
	return nil
}

func normalizeTierName(raw string) (name string, err error) {
	name = strings.TrimSpace(raw)
	if name == "" {
		return "", membershipenums.Err(membershipenums.ErrInvalidParam)
	}
	if len([]rune(name)) > tierNameMaxLen {
		return "", membershipenums.Err(membershipenums.ErrInvalidParam)
	}
	return name, nil
}

func normalizeRemark(raw string) (string, error) {
	remark := strings.TrimSpace(raw)
	if len([]rune(remark)) > remarkMaxLen {
		return "", membershipenums.Err(membershipenums.ErrInvalidParam)
	}
	return remark, nil
}

func validateThreshold(amount int64) error {
	if amount < 0 {
		return membershipenums.Err(membershipenums.ErrThresholdInvalid)
	}
	return nil
}

func normalizeEntitlements(items []membershipdto.EntitlementReq) (rows []*membershipmodel.EntitlementEntity, err error) {
	byKind := map[string]int64{}
	for _, item := range items {
		kind := strings.TrimSpace(item.Kind)
		switch kind {
		case membershipenums.KindFreeShipping:
			if item.ValueInt != 0 && item.ValueInt != 1 {
				return nil, membershipenums.Err(membershipenums.ErrEntitlementValue)
			}
		case membershipenums.KindDiscount:
			if item.ValueInt < 1 || item.ValueInt > 100 {
				return nil, membershipenums.Err(membershipenums.ErrEntitlementValue)
			}
		default:
			return nil, membershipenums.Err(membershipenums.ErrEntitlementKind)
		}
		byKind[kind] = item.ValueInt
	}

	rows = make([]*membershipmodel.EntitlementEntity, 0, len(byKind))
	for _, kind := range membershipenums.EntitlementKinds {
		if value, ok := byKind[kind]; ok {
			rows = append(rows, &membershipmodel.EntitlementEntity{Kind: kind, ValueInt: value})
		}
	}
	return rows, nil
}

func pickDefaultTier(tiers []*membershipmodel.TierEntity) *membershipmodel.TierEntity {
	for _, tier := range tiers {
		if tier != nil && tier.IsDefault {
			return tier
		}
	}
	return nil
}

func toJSONTime(t time.Time) utils.JSONTime { return utils.JSONTime(t) }

func toTierResp(e *membershipmodel.TierEntity, ents []*membershipmodel.EntitlementEntity) *membershipdto.TierResp {
	res := &membershipdto.TierResp{
		CanDelete:       !e.IsDefault,
		ID:              e.ID,
		ProjectID:       e.ProjectID,
		Name:            e.Name,
		SortOrder:       e.SortOrder,
		ThresholdAmount: e.ThresholdAmount,
		ThresholdOrders: e.ThresholdOrders, WindowDays: e.WindowDays, RuleMode: e.RuleMode, AutoUpgrade: e.AutoUpgrade, ValidityDays: e.ValidityDays, DowngradePolicy: e.DowngradePolicy,
		IsDefault:    e.IsDefault,
		Remark:       e.Remark,
		Entitlements: make([]membershipdto.EntitlementResp, 0, len(ents)),
		CreateTime:   toJSONTime(e.CreateTime),
		UpdateTime:   toJSONTime(e.UpdateTime),
	}
	for _, ent := range ents {
		switch ent.Kind {
		case membershipenums.KindFreeShipping:
			res.FreeShipping = ent.ValueInt == 1
		case membershipenums.KindDiscount:
			res.HasDiscount = true
			res.DiscountPercent = ent.ValueInt
		}
		res.Entitlements = append(res.Entitlements, membershipdto.EntitlementResp{
			Kind: ent.Kind, ValueInt: ent.ValueInt,
		})
	}
	res.HasEntitlement = res.FreeShipping || res.HasDiscount
	return res
}

func toAssignmentResp(e *membershipmodel.AssignmentEntity, tierName string) *membershipdto.AssignmentResp {
	return &membershipdto.AssignmentResp{
		ID:         e.ID,
		ProjectID:  e.ProjectID,
		UserID:     e.UserID,
		TierID:     e.TierID,
		TierName:   tierName,
		Source:     e.Source,
		AssignedAt: toJSONTime(e.AssignedAt),
		ExpiresAt:  utils.NewJSONTimePtr(e.ExpiresAt),
		UpdateTime: toJSONTime(e.UpdateTime),
	}
}

func tierNameOf(tiers []*membershipmodel.TierEntity, tierID int64) string {
	for _, tier := range tiers {
		if tier != nil && tier.ID == tierID {
			return tier.Name
		}
	}
	return ""
}

func isNotFound(err error) bool {
	return errors.Is(err, gorm.ErrRecordNotFound)
}

func uniqueViolationOn(err error, indexNames ...string) bool {
	if err == nil || !database.IsUniqueViolation(err) {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, name := range indexNames {
		if strings.Contains(msg, strings.ToLower(name)) {
			return true
		}
	}
	return false
}

func (s *Service) projectExists(ctx context.Context, projectID string) error {
	if s.projects == nil {
		return nil
	}
	exists, err := s.projects.Exists(ctx, projectID)
	if err != nil {
		return err
	}
	if !exists {
		return membershipenums.Err(membershipenums.ErrProjectRequired)
	}
	return nil
}

// Resolve 使用同一评估时点重新核验自动身份，防止已过期或已退款权益继续参与结算。
func (s *Service) Resolve(ctx context.Context, projectID string, userID uint64) (*membershipcontract.Membership, error) {
	return s.assessMembership(ctx, projectID, userID, true)
}

// PreviewMembership 复用结算资格评估，但页面读取不锁定分配记录，也不落库。
func (s *Service) PreviewMembership(ctx context.Context, projectID string, userID uint64) (*membershipcontract.Membership, error) {
	return s.assessMembership(ctx, projectID, userID, false)
}

func (s *Service) assessMembership(ctx context.Context, projectID string, userID uint64, persist bool) (*membershipcontract.Membership, error) {
	if err := requireProject(projectID); err != nil {
		return nil, err
	}
	if err := requireUser(userID); err != nil {
		return nil, err
	}
	// 客户读口在事务外取回，避免在持有连接时再次借用同一连接池。
	var customer *usercontract.CustomerBasic
	var customerErr error
	if s.users != nil {
		customer, customerErr = s.users.GetBasic(ctx, userID)
	}
	var res *membershipcontract.Membership
	err := s.model.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {
		readTiers := s.model.ListTiersTx
		if persist {
			readTiers = s.model.AssessmentTiersTx
		}
		tiers, err := readTiers(ctx, tx, projectID)
		if err != nil {
			return err
		}
		def := pickDefaultTier(tiers)
		if def == nil {
			return membershipenums.Err(membershipenums.ErrDefaultTierMissing)
		}
		now := time.Now()
		var old *membershipmodel.AssignmentEntity
		if persist {
			rows, err := s.model.LockAssignmentsTx(ctx, tx, projectID, []uint64{userID})
			if err != nil {
				return err
			}
			if len(rows) > 0 {
				old = &rows[0]
			}
		} else {
			old, err = s.model.GetAssignmentTx(ctx, tx, projectID, userID)
			if err != nil && !isNotFound(err) {
				return err
			}
		}
		if old == nil {
			if s.users == nil {
				return membershipenums.Err(membershipenums.ErrRecalcUnavailable)
			}
			if customerErr != nil {
				return customerErr
			}
			if customer == nil || customer.ID != userID {
				return membershipenums.Err(membershipenums.ErrNotFound)
			}
		}
		var row *membershipmodel.AssignmentEntity
		if old != nil && old.Source == membershipmodel.SourceManual && !expired(old.ExpiresAt, now) {
			row = old
		} else {
			stats, err := s.purchaseStats(ctx, tx, projectID, tiers, []uint64{userID}, now)
			if err != nil {
				return err
			}
			row = evaluateAssignment(projectID, userID, tiers, def, stats, old, now)
			if persist && assignmentChanged(old, row) {
				if _, err = s.model.UpsertAutoBatchTx(ctx, tx, []membershipmodel.AssignmentEntity{*row}); err != nil {
					return err
				}
				persisted, e := s.model.GetAssignmentTx(ctx, tx, projectID, userID)
				if e != nil {
					return e
				}
				row = persisted
			}
		}
		tier := tierByID(tiers, row.TierID)
		if tier == nil {
			return membershipenums.Err(membershipenums.ErrNotFound)
		}
		ents, err := s.model.ListByTierTx(ctx, tx, tier.ID)
		if err != nil {
			return err
		}
		res = &membershipcontract.Membership{UserID: userID, ProjectID: projectID, TierID: tier.ID, TierName: tier.Name, Source: row.Source, AssignedAt: utils.NewJSONTimePtr(&row.AssignedAt), ExpiresAt: utils.NewJSONTimePtr(row.ExpiresAt), IsDefaultTier: tier.IsDefault}
		if !persist && assignmentChanged(old, row) {
			res.AssignedAt = nil
		}
		for _, e := range ents {
			switch e.Kind {
			case membershipenums.KindFreeShipping:
				res.FreeShipping = e.ValueInt == 1
			case membershipenums.KindDiscount:
				res.DiscountPercent = e.ValueInt
			}
		}
		return nil
	})
	return res, err
}
