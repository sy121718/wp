package membershipservice

import (
	membershipdto "go_wp/internal/module/membership/dto"
	membershipenums "go_wp/internal/module/membership/enums"
	"go_wp/pkg/utils/money"
	"go_wp/pkg/utils/sitetz"
	"math"
	"strconv"
	"strings"
	"time"
)

// ParseIntField 把表单里的整数字串转成数值；空串或非法值返回错误。
func ParseIntField(text string) (int64, error) {
	value, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
	if err != nil {
		return 0, membershipenums.Err(membershipenums.ErrInvalidParam)
	}
	return value, nil
}

// ParseYuan 把「元」的字符串按十进制语法精确换算成分。
// 不走浮点：金额一旦经过 float64 就会在边界上漂移。
func ParseYuan(text string) (int64, error) {
	raw := strings.TrimSpace(text)
	if raw == "" {
		return 0, nil
	}
	if strings.Contains(raw, ",") {
		whole, frac, _ := strings.Cut(raw, ".")
		if strings.Contains(frac, ",") {
			return 0, membershipenums.Err(membershipenums.ErrInvalidParam)
		}
		groups := strings.Split(whole, ",")
		if len(groups[0]) < 1 || len(groups[0]) > 3 {
			return 0, membershipenums.Err(membershipenums.ErrInvalidParam)
		}
		for _, g := range groups[1:] {
			if len(g) != 3 {
				return 0, membershipenums.Err(membershipenums.ErrInvalidParam)
			}
		}
		raw = strings.ReplaceAll(raw, ",", "")
	}
	cents, ok := money.ParseYuanToCents(raw)
	if !ok {
		return 0, membershipenums.Err(membershipenums.ErrInvalidParam)
	}
	return cents, nil
}

// membershipdto.UpdateTierReq 把表单投影成 service 入参：只携带页面真正提交的字段。
func UpdateReq(f *membershipdto.TierFormReq) (*membershipdto.UpdateTierReq, error) {
	tierID, err := ParseIntField(f.TierID)
	if err != nil {
		return nil, err
	}
	req := &membershipdto.UpdateTierReq{ProjectID: f.ProjectID, TierID: tierID}
	if strings.TrimSpace(f.Name) != "" {
		name := f.Name
		req.Name = &name
	}
	req.Remark = f.Remark
	if strings.TrimSpace(f.SortOrder) != "" {
		sortOrder, perr := ParseIntField(f.SortOrder)
		if perr != nil || sortOrder < math.MinInt32 || sortOrder > math.MaxInt32 {
			return nil, membershipenums.Err(membershipenums.ErrInvalidParam)
		}
		v := int(sortOrder)
		req.SortOrder = &v
	}
	if strings.TrimSpace(f.ThresholdYuan) != "" {
		threshold, perr := ParseYuan(f.ThresholdYuan)
		if perr != nil {
			return nil, perr
		}
		req.ThresholdAmount = &threshold
	}
	if strings.TrimSpace(f.IsDefault) != "" {
		isDefault := true
		req.IsDefault = &isDefault
	}
	// 抽屉是单表单：权益与基本信息一起提交，因此这里始终整表替换。
	req.Entitlements = Entitlements(f)
	req.ThresholdOrders = &f.ThresholdOrders
	req.WindowDays = &f.WindowDays
	req.RuleMode = &f.RuleMode
	automatic := f.AutoUpgrade != ""
	req.AutoUpgrade = &automatic
	req.ValidityDays = &f.ValidityDays
	req.DowngradePolicy = &f.DowngradePolicy
	return req, nil
}

// Entitlements 把「免运费勾选 + 折扣数字」投影成权益清单。
// 空折扣 = 该等级没有折扣权益（整表替换时即清空）；非数字交给 service 的统一校验拒绝。
func Entitlements(f *membershipdto.TierFormReq) []membershipdto.EntitlementReq {
	items := make([]membershipdto.EntitlementReq, 0, 2)
	if strings.TrimSpace(f.FreeShipping) != "" {
		items = append(items, membershipdto.EntitlementReq{Kind: membershipenums.KindFreeShipping, ValueInt: 1})
	}
	if strings.TrimSpace(f.DiscountPercent) != "" {
		value, err := strconv.ParseInt(strings.TrimSpace(f.DiscountPercent), 10, 64)
		if err != nil {
			value = -1
		}
		items = append(items, membershipdto.EntitlementReq{Kind: membershipenums.KindDiscount, ValueInt: value})
	}
	return items
}

// membershipdto.CreateTierReq 把表单投影成 service 入参。
func CreateReq(f *membershipdto.TierFormReq) (*membershipdto.CreateTierReq, error) {
	threshold, err := ParseYuan(f.ThresholdYuan)
	if err != nil {
		return nil, err
	}
	sortOrder := int64(0)
	if strings.TrimSpace(f.SortOrder) != "" {
		if sortOrder, err = ParseIntField(f.SortOrder); err != nil {
			return nil, err
		}
		if sortOrder < math.MinInt32 || sortOrder > math.MaxInt32 {
			return nil, membershipenums.Err(membershipenums.ErrInvalidParam)
		}
	}
	var remark string
	if f.Remark != nil {
		remark = *f.Remark
	}
	return &membershipdto.CreateTierReq{
		Remark:          remark,
		ProjectID:       f.ProjectID,
		Name:            f.Name,
		SortOrder:       int(sortOrder),
		ThresholdAmount: threshold,
		ThresholdOrders: f.ThresholdOrders, WindowDays: f.WindowDays, RuleMode: f.RuleMode, AutoUpgrade: f.AutoUpgrade != "", ValidityDays: f.ValidityDays, DowngradePolicy: f.DowngradePolicy,
		IsDefault: strings.TrimSpace(f.IsDefault) != "",

		Entitlements: Entitlements(f),
	}, nil
}

// DeleteReq 把删除表单投影成 service 入参。
func DeleteReq(f *membershipdto.DeleteTierFormReq) (*membershipdto.DeleteTierReq, error) {
	tierID, err := ParseIntField(f.TierID)
	if err != nil {
		return nil, err
	}
	return &membershipdto.DeleteTierReq{ProjectID: f.ProjectID, TierID: tierID}, nil
}

// SaveReq 把权益表单投影成 service 入参。
func SaveReq(f *membershipdto.EntitlementFormReq) (*membershipdto.SaveEntitlementsReq, error) {
	tierID, err := ParseIntField(f.TierID)
	if err != nil {
		return nil, err
	}
	items := make([]membershipdto.EntitlementReq, 0, 2)
	if strings.TrimSpace(f.FreeShipping) != "" {
		items = append(items, membershipdto.EntitlementReq{Kind: membershipenums.KindFreeShipping, ValueInt: 1})
	}
	if strings.TrimSpace(f.DiscountPercent) != "" {
		value, perr := strconv.ParseInt(strings.TrimSpace(f.DiscountPercent), 10, 64)
		if perr != nil {
			value = -1
		}
		items = append(items, membershipdto.EntitlementReq{Kind: membershipenums.KindDiscount, ValueInt: value})
	}
	return &membershipdto.SaveEntitlementsReq{ProjectID: f.ProjectID, TierID: tierID, Items: items}, nil
}

// AssignReq 把手工指定表单投影成 service 入参。
func AssignReq(f *membershipdto.AssignFormReq) (*membershipdto.AssignManualReq, error) {
	userID, err := ParseUintField(f.UserID)
	if err != nil {
		return nil, err
	}
	tierID, err := ParseIntField(f.TierID)
	if err != nil {
		return nil, err
	}
	var expires *time.Time
	if strings.TrimSpace(f.ExpiresAt) != "" {
		at, e := sitetz.ParseDateTime(f.ExpiresAt)
		if e != nil {
			return nil, membershipenums.Err(membershipenums.ErrInvalidParam)
		}
		expires = &at
	}
	return &membershipdto.AssignManualReq{ProjectID: f.ProjectID, UserID: userID, TierID: tierID, ExpiresAt: expires}, nil
}

// UnlockReq 把解除锁定表单投影成 service 入参。
func UnlockReq(f *membershipdto.UnlockFormReq) (*membershipdto.UnlockManualReq, error) {
	userID, err := ParseUintField(f.UserID)
	if err != nil {
		return nil, err
	}
	return &membershipdto.UnlockManualReq{ProjectID: f.ProjectID, UserID: userID}, nil
}

// ParseUintField 把表单里的无符号整数字串转成数值；空串或非法值返回错误。
func ParseUintField(text string) (uint64, error) {
	value, err := strconv.ParseUint(strings.TrimSpace(text), 10, 64)
	if err != nil {
		return 0, membershipenums.Err(membershipenums.ErrInvalidParam)
	}
	return value, nil
}
