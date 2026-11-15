package builder

import (
	"go_wp/pkg/builder/core"

	"github.com/google/uuid"
)

func ClonePageWithNewIDs(page *Page) *Page {
	if page == nil {
		return nil
	}
	cloned := *page
	cloned.Root = core.CloneNodes(page.Root, func(string) string { return uuid.NewString() })
	return &cloned
}
