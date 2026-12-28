package userservice

import (
	"context"
	projectcontract "go_wp/internal/module/project/contract"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	usercontract "go_wp/internal/module/user/contract"
	userenums "go_wp/internal/module/user/enums"
	usermodel "go_wp/internal/module/user/model"
	"go_wp/pkg/crypto"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/rls"
	"gorm.io/gorm"
)

const wishLimit = 60
const comparisonLimit = 4

type savedContents struct {
	Overflow bool     `json:"overflow,omitempty"`
	Wishlist []string `json:"wishlist,omitempty"`
	Compare  []string `json:"compare,omitempty"`
}

func savedOwnerKey(who usercontract.SavedOwner) (string, error) {
	if uuid.Validate(who.ProjectID) != nil || uuid.Validate(who.SiteID) != nil {
		return "", userenums.Err(userenums.ErrInvalidParam)
	}
	if who.UserID != 0 {
		return "user:" + strconv.FormatUint(who.UserID, 10), nil
	}
	if uuid.Validate(who.GuestKey) != nil {
		return "", userenums.Err(userenums.ErrNotLoggedIn)
	}
	return "guest:" + crypto.Sha256(who.GuestKey), nil
}

func readSaved(row *usermodel.SavedList, now time.Time) (savedContents, error) {
	var parts savedContents
	if row == nil || row.ExpiresAt != nil && !now.Before(*row.ExpiresAt) {
		return parts, nil
	}
	err := json.Unmarshal(row.Contents, &parts)
	return parts, err
}

func (s *Service) SavedProducts(ctx context.Context, who usercontract.SavedOwner) (usercontract.SavedProducts, error) {
	var result usercontract.SavedProducts
	key, err := savedOwnerKey(who)
	if err != nil {
		return result, err
	}
	row, err := s.m.GetSaved(ctx, who.ProjectID, who.SiteID, key)
	if err != nil {
		return result, err
	}
	parts, err := readSaved(row, time.Now())
	if err != nil {
		return result, err
	}
	// 登录合并超过当前展示位时保留所有选择，移除前排后顺序补位。
	result.Overflow = parts.Overflow
	result.Wishlist = parts.Wishlist[:min(len(parts.Wishlist), wishLimit)]
	result.Compare = parts.Compare[:min(len(parts.Compare), comparisonLimit)]
	result.MoreWishlist = len(parts.Wishlist) - len(result.Wishlist)
	result.MoreCompare = len(parts.Compare) - len(result.Compare)
	return result, nil
}

func (s *Service) ChangeSavedProducts(ctx context.Context, who usercontract.SavedOwner, list, op, variant string) error {
	key, err := savedOwnerKey(who)
	if err != nil {
		return err
	}
	if (list != "wishlist" && list != "compare") || (op != "add" && op != "remove" && op != "clear") || (op == "clear" && variant != "") || (op != "clear" && uuid.Validate(variant) != nil) {
		return userenums.Err(userenums.ErrInvalidParam)
	}
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, who.ProjectID); err != nil {
			return err
		}
		row, err := s.m.LockSavedTx(ctx, tx, who.ProjectID, who.SiteID, key, op == "add")
		if err != nil || row == nil {
			return err
		}
		now := time.Now().UTC()
		parts, err := readSaved(row, now)
		if err != nil {
			return err
		}
		items, limit := &parts.Wishlist, wishLimit
		if list == "compare" {
			items, limit = &parts.Compare, comparisonLimit
		}
		pos := slices.Index(*items, variant)
		switch op {
		case "add":
			if pos >= 0 {
				return nil
			}
			if len(*items) >= limit {
				return userenums.Err(userenums.ErrSavedFull)
			}
			*items = append(*items, variant)
		case "remove":
			if pos >= 0 {
				*items = slices.Delete(*items, pos, pos+1)
			}
		case "clear":
			*items = nil
		}
		if len(parts.Wishlist)+len(parts.Compare) == 0 {
			return s.m.DeleteSavedTx(ctx, tx, row)
		}
		row.Contents, err = json.Marshal(parts)
		if err != nil {
			return err
		}
		row.UpdateTime = now
		if who.UserID == 0 {
			expiry := now.Add(30 * 24 * time.Hour)
			row.ExpiresAt = &expiry
		}
		if err := s.m.ReplaceSavedTx(ctx, tx, row); err != nil {
			return err
		}
		return s.m.PruneSavedTx(ctx, tx, who.ProjectID, who.SiteID, now)
	})
}

func mergeSaved(member, guest []string, limit int) ([]string, bool) {
	seen := make(map[string]bool, len(member)+len(guest))
	merged := make([]string, 0, len(member)+len(guest))
	for _, items := range [][]string{member, guest} {
		for _, id := range items {
			if !seen[id] {
				seen[id] = true
				merged = append(merged, id)
			}
		}
	}
	// 另留一组同等容量的候补位，反复登录无法无限扩充。会员原有清单始终优先。
	return merged[:min(len(merged), limit*2)], len(merged) > limit*2
}

// 登录会话签发、清单归属转移在同一事务内。只消费匿名清单，不读取前一个登录账号。
func (s *Service) claimSavedTx(ctx context.Context, tx *gorm.DB, meta SessionMeta, userID uint64, now time.Time) error {
	who := meta.SavedGuest
	if who.ProjectID == "" || who.SiteID == "" || who.GuestKey == "" {
		return nil
	}
	if s.features == nil {
		return nil
	}
	enabled := s.features.Features(who.ProjectID, who.SiteID)
	if !enabled.Has(projectcontract.FeatureWishlist | projectcontract.FeatureCompare) {
		return nil
	}
	who.UserID = 0
	guestKey, err := savedOwnerKey(who)
	if err != nil {
		return err
	}
	if err := rls.ScopeTx(tx, who.ProjectID); err != nil {
		return err
	}
	guest, err := s.m.LockSavedTx(ctx, tx, who.ProjectID, who.SiteID, guestKey, false)
	if err != nil || guest == nil {
		return err
	}
	pending, err := readSaved(guest, now)
	if err != nil {
		return err
	}
	// 清单共用一行。只转移已开启的分区，另一份匿名清单保留原归属和原到期日。
	takeWish := enabled.Has(projectcontract.FeatureWishlist) && len(pending.Wishlist) > 0
	takeCompare := enabled.Has(projectcontract.FeatureCompare) && len(pending.Compare) > 0
	if !takeWish && !takeCompare {
		return nil
	}
	who.UserID = userID
	key, err := savedOwnerKey(who)
	if err != nil {
		return err
	}
	account, err := s.m.LockSavedTx(ctx, tx, who.ProjectID, who.SiteID, key, true)
	if err != nil {
		return err
	}
	current, err := readSaved(account, now)
	if err != nil {
		return err
	}
	var wishFull, comparisonFull bool
	if takeWish {
		current.Wishlist, wishFull = mergeSaved(current.Wishlist, pending.Wishlist, wishLimit)
		pending.Wishlist = nil
	}
	if takeCompare {
		current.Compare, comparisonFull = mergeSaved(current.Compare, pending.Compare, comparisonLimit)
		pending.Compare = nil
	}
	current.Overflow = wishFull || comparisonFull
	account.Contents, err = json.Marshal(current)
	if err != nil {
		return err
	}
	account.UpdateTime = now
	if err := s.m.ReplaceSavedTx(ctx, tx, account); err != nil {
		return err
	}
	if len(pending.Wishlist)+len(pending.Compare) == 0 {
		return s.m.DeleteSavedTx(ctx, tx, guest)
	}
	guest.Contents, err = json.Marshal(pending)
	if err != nil {
		return err
	}
	guest.UpdateTime = now
	return s.m.ReplaceSavedTx(ctx, tx, guest)
}
