import importlib.util
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location('authz', Path(__file__).with_name('check-page-endpoint-authz.py'))
authz = importlib.util.module_from_spec(spec)
spec.loader.exec_module(authz)

class VisitorRouteShapeTest(unittest.TestCase):
    def routes(self, source):
        clean, mask = authz.strip_comments(source)
        return [authz.site_api_route(clean, mask, at, authz.first_string_literal(authz.split_args(args)[0])) for at,args in authz.iter_calls(clean,mask,'.POST(')]

    def test_resolves_visitor_group_and_private_child(self):
        self.assertEqual(self.routes('''func setup(router *gin.Engine) {
 api := router.Group("/api/site/user", VisitorCSRFMiddleware())
 api.POST("/login", h.Login)
 own := api.Group("", requireSiteUser())
 own.POST("/profile", h.Profile)
}'''), [True,True])

    def test_does_not_accept_admin_api_or_similarly_named_path(self):
        self.assertEqual(self.routes('''func setup(router *gin.Engine) {
 admin := router.Group("/admin")
 admin.POST("/api/site/user/login", h.Login)
 api := router.Group("/api/siteevil/user")
 api.POST("/login", h.Login)
 router.POST("/api/product/create", h.Create)
}'''), [False,False,False])

    def test_same_variable_in_other_function_does_not_inherit_public_scope(self):
        self.assertEqual(self.routes('''func public(router *gin.Engine) {
 g := router.Group("/api/site/cart", middleware...)
 g.POST("/add", h.Add)
}
func admin(router *gin.Engine) {
 g := router.Group("/admin")
 g.POST("/delete", h.Delete)
}'''), [True,False])


class RouteGroupShapeTest(unittest.TestCase):
    """*mw.RouteGroup 的识别：平台入口 API 与派生组免检，原生 gin 组仍须显式挂 Casbin。"""

    def protected(self, source):
        clean, mask = authz.strip_comments(source)
        rg_vars = authz.route_group_vars(clean)
        out = []
        for at, args in authz.iter_calls(clean, mask, '.POST('):
            owner = authz.receiver_of(clean, at) or authz.chained_group_receiver(clean, at)
            out.append(owner in rg_vars or any('CasbinMiddleware' in a for a in authz.split_args(args)[1:]))
        return out

    def test_struct_field_api_group_is_protected(self):
        # m.platform.API 的真实类型是 *mw.RouteGroup（pkg/platform/platform.go），
        # /api 组链已在装配层挂好 Casbin；派生子组继承父链。
        self.assertEqual(self.protected('''func (m *WebhookModule) Setup() {
 group := m.platform.API.Group("/webhook")
 group.POST("/endpoint/save", h.Save)
 sub := group.Group("/sub")
 sub.POST("/endpoint/delete", h.Delete)
}'''), [True, True])

    def test_native_admin_pages_group_still_requires_casbin(self):
        # AdminPages 是 *web.Router：没有显式挂 Casbin 就必须被判为未受保护。
        self.assertEqual(self.protected('''func setup(m *Module) {
 group := m.platform.AdminPages.Group("/admin").Scene("demo")
 group.POST("/escape", h.Escape).Fragment()
 guarded := group.Group("/ok")
 guarded.POST("/save", CasbinMiddlewareForPath("/api/x/save"), h.Save).Fragment()
}'''), [False, True])

    def test_chained_scene_and_protocol_on_api_group_stay_protected(self):
        self.assertEqual(self.protected('''func setup(m *Module) {
 g := m.platform.API.Group("/product").Scene("product").JSON()
 g.POST("/create", h.Create).Fragment()
 g.Group("/sub").Scene("sub").POST("/save", h.Save)
}'''), [True, True])


if __name__ == '__main__':
    unittest.main()
