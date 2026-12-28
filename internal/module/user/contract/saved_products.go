package usercontract

import "context"

// SavedOwner 仅由站点上下文与已验签会话创建，匿名键不从表单读取。
type SavedOwner struct {
	ProjectID, SiteID, GuestKey string
	UserID                      uint64
}

type SavedProducts struct {
	Overflow                  bool
	Wishlist                  []string
	Compare                   []string
	MoreWishlist, MoreCompare int
}

type SavedLists interface {
	SavedProducts(context.Context, SavedOwner) (SavedProducts, error)
	ChangeSavedProducts(ctx context.Context, owner SavedOwner, list, operation, variant string) error
}
