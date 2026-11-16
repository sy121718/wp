package support

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	mw "go_wp/pkg/middleware"
	"go_wp/pkg/wiring"
)

// NewCaps 造一个只含平台句柄的装配容器，供只挂单个模块路由的用例使用。
//
// 模块入口现在从容器取依赖（wiring.Must）；用例里需要跨模块能力时，
// 再往返回的容器补 Provide 即可。
func NewCaps(db *gorm.DB, engine *gin.Engine, api *gin.RouterGroup) *wiring.Caps {
	reg := mw.NewRegistry()
	caps := wiring.New()
	wiring.Provide(caps, db)
	wiring.Provide(caps, engine)
	wiring.ProvideNamed[*gin.RouterGroup](caps, wiring.NameAPI, api)
	wiring.Provide(caps, reg)
	wiring.Provide(caps, mw.NewRouteGroupIn(reg, api))
	return caps
}
