package facing

type BlockedItem struct {
	ID        string
	Name      string
	ReasonKey string
	Fallback  string
}

type BlockedError interface {
	error
	BlockedItems() []BlockedItem
}

type blockedError struct {
	error
	items []BlockedItem
}

func (e *blockedError) Unwrap() error               { return e.error }
func (e *blockedError) BlockedItems() []BlockedItem { return e.items }

// WithBlockedItems 给业务错误附加被拒绝的目标，保留原错误的状态和取词事实。
func WithBlockedItems(err error, items []BlockedItem) error {
	if err == nil || len(items) == 0 {
		return err
	}
	return &blockedError{error: err, items: items}
}
