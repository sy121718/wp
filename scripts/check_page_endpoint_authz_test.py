import importlib.util
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location('authz', Path(__file__).with_name('check-page-endpoint-authz.py'))
authz = importlib.util.module_from_spec(spec)
spec.loader.exec_module(authz)

def parse_fixture(source):
    if not source.startswith("package "):
        source = 'package demo\nimport mw "go_wp/pkg/middleware"\n' + source
    return authz.strip_comments(source)


class VisitorRouteShapeTest(unittest.TestCase):
    def routes(self, source):
        clean, mask = parse_fixture(source)
        return [authz.site_api_route(clean, mask, at, authz.first_string_literal(authz.split_args(args)[0])) for at,args in authz.iter_calls(clean,mask,'.POST(')]

    def test_resolves_visitor_group_and_private_child(self):
        self.assertEqual(self.routes('''func setup(router *web.Router) {
 api := router.Group("/api/site/user", VisitorCSRFMiddleware())
 api.POST("/login", h.Login)
 own := api.Group("", requireSiteUser())
 own.POST("/profile", h.Profile)
}'''), [True,True])

    def test_does_not_accept_admin_api_or_similarly_named_path(self):
        self.assertEqual(self.routes('''func setup(router *web.Router) {
 admin := router.Group("/admin")
 admin.POST("/api/site/user/login", h.Login)
 api := router.Group("/api/siteevil/user")
 api.POST("/login", h.Login)
 router.POST("/api/product/create", h.Create)
}'''), [False,False,False])

    def test_same_variable_in_other_function_does_not_inherit_public_scope(self):
        self.assertEqual(self.routes('''func public(router *web.Router) {
 g := router.Group("/api/site/cart", middleware...)
 g.POST("/add", h.Add)
}
func admin(router *web.Router) {
 g := router.Group("/admin")
 g.POST("/delete", h.Delete)
}'''), [True,False])


class RouteGroupShapeTest(unittest.TestCase):
    """只按实际来源继承鉴权链，普通页面组仍须挂 Casbin。"""

    def protected(self, source):
        clean, mask = authz.strip_comments('package demo\nimport mw "go_wp/pkg/middleware"\n' + source)
        proof = authz.route_proofs([("demo.go", clean, mask)])["demo.go"]
        return [proof.get(str(at)) in ("route_group", "guarded")
                for at, _ in authz.iter_calls(clean, mask, ".POST(")]

    def test_struct_field_api_group_is_protected(self):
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
 guarded.POST("/save", mw.CasbinMiddlewareForPath("/api/x/save"), h.Save).Fragment()
}'''), [False, True])

    def test_action_groups_preserve_authorization_source(self):
        self.assertEqual(self.protected('''func setup(m *Module) {
 api := m.platform.API.Action()
 api.POST("/ok", h.Save)
 admin := m.platform.AdminPages.Action()
 admin.POST("/escape", h.Escape).Action()
 admin.POST("/allowed", mw.CasbinMiddlewareForPath("/api/x/save"), h.Save).Action()
}'''), [True, False, True])

    def test_chained_scene_and_protocol_on_api_group_stay_protected(self):
        self.assertEqual(self.protected('''func setup(m *Module) {
 g := m.platform.API.Group("/product").Scene("product").JSON()
 g.POST("/create", h.Create).Fragment()
 g.Group("/sub").Scene("sub").POST("/save", h.Save)
}'''), [True, True])


class WriteMethodScanTest(unittest.TestCase):
    """POST/PUT/PATCH/DELETE 四种写方法都进扫描：漏挂鉴权必须失败，挂了必须通过。"""

    REL = 'internal/module/demo/inbound/http/demo_router.go'

    def scan(self, source, allow=None):
        clean, mask = parse_fixture(source)
        return authz.scan_source(self.REL, clean, mask, allow or {}, {'VisitorCSRFMiddleware'})

    def test_patch_and_delete_without_casbin_fail(self):
        hits, used, stats = self.scan('''func setup(router *web.Router) {
 group := router.Group("/admin")
 group.PATCH("/save", h.Save)
 group.DELETE("/remove", h.Remove)
}''')
        self.assertEqual([h[2:4] for h in hits], [('PATCH', '/save'), ('DELETE', '/remove')])
        self.assertEqual({h[4] for h in hits}, {'casbin'})
        self.assertEqual(stats['total'], 2)
        self.assertEqual(used, set())

    def test_patch_and_delete_with_casbin_pass(self):
        hits, _, stats = self.scan('''func setup(router *web.Router) {
 group := router.Group("/admin")
 group.PATCH("/save", mw.CasbinMiddlewareForPath("/api/x/save"), h.Save)
 group.DELETE("/remove", mw.CasbinMiddlewareForPath("/api/x/remove"), h.Remove)
}''')
        self.assertEqual(hits, [])
        self.assertEqual(stats['guarded'], 2)
        self.assertEqual(stats['total'], 2)

    def test_put_is_scanned_and_requires_guard(self):
        hits, _, stats = self.scan('''func setup(router *web.Router) {
 group := router.Group("/admin")
 group.PUT("/replace", h.Replace)
}''')
        self.assertEqual([h[2] for h in hits], ['PUT'])
        self.assertEqual(stats['total'], 1)

    def test_allow_uses_distinct_group_prefixes(self):
        src = """func setup(p *platform.Platform, adminPages *web.Router) {
 api := p.BaseAPI.Group("/admin")
 api.POST("/logout", h.API)
 adminPages.POST("/logout", h.Page)
 adminPages.Group("/another").POST("/logout", h.Other)
}"""
        allow = {('POST', self.REL, '/admin/logout'): '仅后台菜单'}
        hits, used, _ = self.scan(src, allow)
        self.assertEqual([h[3] for h in hits], ['/api/admin/logout','/admin/another/logout'])
        self.assertEqual(used, set(allow))

    def test_allow_entry_is_indexed_by_method(self):
        source = '''func setup(router *web.Router) {
 group := router.Group("/admin")
 group.POST("/save", h.Save)
}'''
        wrong_method = {(('DELETE', self.REL, '/save')): '只登记了 DELETE'}
        hits, used, stats = self.scan(source, wrong_method)
        self.assertEqual([h[2] for h in hits], ['POST'])
        self.assertEqual(used, set())
        self.assertEqual(stats['allowed'], 0)

        right_method = {(('POST', self.REL, '/save')): '登记为 POST'}
        hits, used, stats = self.scan(source, right_method)
        self.assertEqual(hits, [])
        self.assertEqual(used, set(right_method))
        self.assertEqual(stats['allowed'], 1)


class VisitorSiteWriteTest(unittest.TestCase):
    """/api/site/ 写方法必须挂访客 CSRF（可直接、经组实参或经组合根中间件字段注入）或显式豁免。"""

    REL = 'internal/module/demo/inbound/http/demo_router.go'

    def scan(self, source, allow=None, csrf_names=None):
        clean, mask = parse_fixture(source)
        return authz.scan_source(self.REL, clean, mask, allow or {}, csrf_names or {'VisitorCSRFMiddleware'})

    def test_site_write_without_visitor_csrf_fails(self):
        hits, _, stats = self.scan('''func setup(router *web.Router) {
 group := router.Group("/api/site/cart")
 group.POST("/add", h.Add)
 group.PATCH("/quantity", h.Quantity)
 group.DELETE("/clear", h.Clear)
}''')
        self.assertEqual([h[2:4] for h in hits], [
            ('POST', '/add'), ('PATCH', '/quantity'), ('DELETE', '/clear'),
        ])
        self.assertEqual({h[4] for h in hits}, {'site-csrf'})
        self.assertEqual(stats['total'], 3)

    def test_site_write_with_visitor_csrf_on_group_passes(self):
        hits, _, stats = self.scan('''func setup(router *web.Router) {
 group := router.Group("/api/site/cart", VisitorCSRFMiddleware())
 group.POST("/add", h.Add)
 sub := group.Group("/ui")
 sub.PATCH("/quantity", h.Quantity)
}''')
        self.assertEqual(hits, [])
        self.assertEqual(stats['site_api'], 2)

    def test_site_write_with_visitor_csrf_on_route_passes(self):
        hits, _, stats = self.scan('''func setup(router *web.Router) {
 group := router.Group("/api/site/cart")
 group.POST("/add", VisitorCSRFMiddleware(), h.Add)
}''')
        self.assertEqual(hits, [])
        self.assertEqual(stats['site_api'], 1)

    def test_site_write_allow_entry_satisfies_and_is_tracked(self):
        source = '''func setup(router *web.Router) {
 group := router.Group("/api/site/payments")
 group.POST("/webhook/:id", h.Webhook)
}'''
        allow = {('POST', self.REL, '/webhook/:id'): '验签回调'}
        hits, used, stats = self.scan(source, allow)
        self.assertEqual(hits, [])
        self.assertEqual(used, set(allow))
        self.assertEqual(stats['allowed'], 1)

        stale_allow = {('POST', self.REL, '/not-registered'): '过期'}
        hits, used, stats = self.scan(source, stale_allow)
        self.assertEqual([h[4] for h in hits], ['site-csrf'])
        self.assertEqual(used, set())
        self.assertEqual(stats['allowed'], 0)

    def test_visitor_csrf_names_follow_composition_root_field(self):
        root = '''func install(w *moduleWiring) {
 m := NewModule(ModuleDeps{
  PublicMiddleware: []web.Middleware{
   userhttp.VisitorIdentityMiddleware(users),
   userhttp.VisitorCSRFMiddleware(),
  },
 })
}'''
        module = '''func (m *Module) Setup() {
 g := p.Router.Group("/api/site/cart", m.Deps.PublicMiddleware...)
 g.POST("/add", h.Add)
}'''
        clean_root, _ = authz.strip_comments(root)
        names = authz.visitor_csrf_names([('internal/routers/install.go', clean_root)])
        self.assertIn('PublicMiddleware', names)
        hits, _, stats = self.scan(module, csrf_names=names)
        self.assertEqual(hits, [])
        self.assertEqual(stats['site_api'], 1)

    def test_visitor_csrf_names_does_not_taint_group_variable(self):
        source = '''func setup(router *web.Router) {
 g := router.Group("/api/site/cart", m.Deps.PublicMiddleware...)
 g.POST("/add", h.Add)
}'''
        clean, _ = parse_fixture(source)
        names = authz.visitor_csrf_names([('internal/module/x/router.go', clean)])
        self.assertNotIn('g', names)



class LocalMiddlewareTest(unittest.TestCase):
    def scan(self, source):
        rel = 'internal/module/demo/inbound/http/router.go'
        clean, mask = parse_fixture(source)
        names = authz.visitor_csrf_names([(rel, clean)])
        hits, _, stats = authz.scan_source(rel, clean, mask, {}, names)
        return [(h[3], h[4]) for h in hits], stats

    def test_real_guard_only_protects_wrapped_first_route_argument(self):
        hits, stats = self.scan('''package demo
import (
 auth "go_wp/pkg/middleware"
)
func mount(pages *web.Router) {
 auth.GuardFragment(
  pages.Group("").Fragment().POST("/ok", h.Save).Name("admin.save"),
  "/api/save",
 )
 pages.POST("/neighbour", h.Save)
 auth.GuardFragmentAs(pages.PATCH("/patch", h.Save), "/api/save", "POST")
 other.GuardFragment(pages.POST("/fake", h.Save), "/api/save")
 auth.GuardFragment(choose(pages.POST("/nested", h.Save)), "/api/save")
 auth.GuardFragment(handle, pathOf(pages.POST("/second", h.Save)))
 // auth.GuardFragment(pages.POST("/comment", h.Save), "/api/save")
}
func another(pages *web.Router) {
 auth := fake{}
 auth.GuardFragment(pages.POST("/shadow", h.Save), "/api/save")
}''')
        self.assertEqual(hits, [(path, 'casbin') for path in
                                ('/neighbour', '/fake', '/nested', '/second', '/shadow')])
        self.assertEqual(stats['guarded'], 2)

    def test_only_real_guards_before_use_in_the_same_scope(self):
        hits, stats = self.scan('''package demo
import auth "go_wp/pkg/middleware"
func setup(pages *web.Router) {
 guard := auth.CasbinMiddlewareForPath("/api/save")
 pages.POST("/ok", guard, h.Save)
 pages.POST("/neighbour", h.Save)
 pages.POST("/wrapper", fake(guard), h.Save)
 pages.POST("/text", fake("auth.CasbinMiddleware()"), h.Save)
 pages.POST("/comment", /*auth.CasbinMiddleware()*/ h.Save)
 pages.POST("/lookalike", auth.CasbinMiddlewareForPathFake("/api/save"), h.Save)
 pages.POST("/other", other.CasbinMiddlewareForPath("/api/save"), h.Save)
 {
   guard := fake()
   pages.POST("/shadow", guard, h.Save)
 }
 pages.POST("/outer", guard, h.Save)
 guard = fake()
 pages.POST("/overwritten", guard, h.Save)
}
func another(pages *web.Router, guard web.Middleware) {
 pages.POST("/other-func", guard, h.Save)
}''')
        self.assertEqual(hits, [(path, 'casbin') for path in
            ('/neighbour','/wrapper','/text','/comment','/lookalike','/other','/shadow','/overwritten','/other-func')])
        self.assertEqual(stats['guarded'], 2)

    def test_group_use_is_local_and_not_retroactive(self):
        hits, stats = self.scan('''package demo
import mw "go_wp/pkg/middleware"
func setup(pages *web.Router) {
 g := pages.Group("/a")
 before := g.Group("/before")
 g.POST("/early", h.Save)
 g.Use(mw.CasbinMiddleware())
 g.POST("/ok", h.Save)
 before.POST("/old", h.Save)
 g.Group("/sub").POST("/nested", h.Save)
 b := pages.Group("/b")
 if enabled { b.Use(mw.CasbinMiddleware()) }
 b.POST("/conditional", h.Save)
 g = b
 g.POST("/overwritten", h.Save)
}
func another(pages *web.Router) {
 g := pages.Group("/a")
 g.POST("/other", h.Save)
}''')
        self.assertEqual(hits, [(path, 'casbin') for path in
            ('/early','/old','/conditional','/overwritten','/other')])
        self.assertEqual(stats['guarded'], 2)

    def test_wrong_import_does_not_prove_guard(self):
        hits, _ = self.scan('''package demo
import mw "example.com/middleware"
func mount(pages *web.Router) {
 mw.GuardFragment(pages.POST("/fake", h.Save), "/api/save")
}''')
        self.assertEqual(hits, [('/fake','casbin')])

    def test_append_is_local_and_group_uses_snapshot(self):
        hits, stats = self.scan('''func mount(engine *web.Router, publicMW []web.Middleware) {
 chain := make([]web.Middleware, 0, len(publicMW)+2)
 chain = append(chain, publicMW...)
 before := engine.Group("/api/site/before", chain...)
 chain = append(chain, attachUserSession(h.svc), VisitorCSRFMiddleware())
 api := engine.Group("/api/site/user", chain...)
 sub := api.Group("/ui").Fragment()
 chain = publicMW
 after := engine.Group("/api/site/after", chain...)
 before.POST("/early", h.Save)
 api.POST("/ok", h.Save)
 sub.POST("/nested", h.Save)
 after.POST("/overwritten", h.Save)
}
func different(engine *web.Router, chain []web.Middleware) {
 api := engine.Group("/api/site/other", chain...)
 api.POST("/other", h.Save)
}''')
        self.assertEqual(hits, [(path, 'site-csrf') for path in ('/early','/overwritten','/other')])
        self.assertEqual(stats['site_api'], 2)

    def test_slice_literal_and_append_preserve_existing_guard(self):
        hits, stats = self.scan('''func setup(router *web.Router) {
 chain := []web.Middleware{VisitorCSRFMiddleware()}
 chain = append(chain, extra)
 api := router.Group("/api/site/user", chain...)
 api.POST("/save", h.Save)
 chain, other = nil, nil
 api = router.Group("/api/site/other", chain...)
 api.POST("/unprotected", h.Save)
}''')
        self.assertEqual(hits, [('/unprotected', 'site-csrf')])
        self.assertEqual(stats['site_api'], 1)

    def test_shadowed_middleware_parameter(self):
        hits, _ = self.scan('''package demo
import mw "go_wp/pkg/middleware"
func setup(pages *web.Router, mw *fake.Guard) {
 mw.GuardFragment(pages.POST("/fake", h.Save), "/api/save")
}''')
        self.assertEqual(hits, [('/fake', 'casbin')])

    def test_conditional_shadowed_or_replaced_slice_does_not_prove_csrf(self):
        for mutation in (
            'chain = append(chain, fake.VisitorCSRFMiddleware())',
            'chain = append(chain, fake("VisitorCSRFMiddleware"))',
            'chain = append(chain, wrap(VisitorCSRFMiddleware()))',
            'if guard {\n chain = append(chain, VisitorCSRFMiddleware())\n }',
            'VisitorCSRFMiddleware := fake\n chain = append(chain, VisitorCSRFMiddleware())',
            'chain = append(chain, VisitorCSRFMiddleware())\n chain = chain[:0]',
            'chain = append(chain, VisitorCSRFMiddleware())\n chain = append(other, extra)',
            'chain = append(chain, VisitorCSRFMiddleware())\n if bad { chain = nil }',
            'chain = append(chain, VisitorCSRFMiddleware())\n chain[0] = fake',
            'chain = append(chain, VisitorCSRFMiddleware())\n clear(chain)',
        ):
            with self.subTest(mutation=mutation):
                hits, _ = self.scan('''func mount(engine *web.Router) {
 chain := []web.Middleware{}
 ''' + mutation + '''
 api := engine.Group("/api/site/user", chain...)
 api.POST("/write", h.Save)
}''')
                self.assertEqual(hits, [('/write','site-csrf')])


class NestedGroupInheritanceTest(unittest.TestCase):
    """嵌套 Group 与链式协议/场景修饰：覆盖有保护、缺保护、重赋值、遮蔽与条件 Use。"""

    REL = 'internal/module/demo/inbound/http/demo_router.go'

    def scan(self, source):
        clean, mask = parse_fixture(source)
        names = authz.visitor_csrf_names([(self.REL, clean)])
        return authz.scan_source(self.REL, clean, mask, {}, names)

    def test_chained_scene_and_json_nested_group_inherits_csrf(self):
        hits, _, stats = self.scan('''func setup(router *web.Router, middleware []web.Middleware) {
 middleware = []web.Middleware{VisitorCSRFMiddleware()}
 publicAPI := router.Scene("order").Group("/api/site/orders", middleware...)
 returns := publicAPI.JSON().Group("", rateLimit(), requireVisitor())
 returns.POST("/returns", h.RequestReturn)
 returns.Fragment().POST("/ui/returns", h.RequestReturn)
}''')
        self.assertEqual(hits, [])
        self.assertEqual(stats['site_api'], 2)

    def test_chained_scene_and_json_nested_group_without_csrf_fails(self):
        hits, _, stats = self.scan('''func setup(router *web.Router) {
 publicAPI := router.Scene("order").Group("/api/site/orders")
 returns := publicAPI.JSON().Group("", requireVisitor())
 returns.POST("/returns", h.RequestReturn)
 returns.Fragment().POST("/ui/returns", h.RequestReturn)
}''')
        self.assertEqual([(h[2], h[3], h[4]) for h in hits], [
            ('POST', '/returns', 'site-csrf'),
            ('POST', '/ui/returns', 'site-csrf'),
        ])
        self.assertEqual(stats['site_api'], 0)

    def test_shadowed_and_reassigned_group_do_not_inherit_wrong_csrf(self):
        hits, _, stats = self.scan('''func setup(router *web.Router) {
 g := router.Group("/api/site/orders", VisitorCSRFMiddleware())
 {
  g := router.Group("/api/site/orders")
  g.POST("/shadow-bad", h.Bad)
 }
 g.POST("/outer-ok", h.Ok)

 unguarded := router.Group("/api/site/cart")
 child := unguarded.JSON().Group("")
 unguarded = router.Group("/api/site/cart", VisitorCSRFMiddleware())
 child.POST("/stale-child-bad", h.Bad)
 unguarded.POST("/reassigned-ok", h.Ok)
}''')
        self.assertEqual([(h[3], h[4]) for h in hits], [
            ('/shadow-bad', 'site-csrf'),
            ('/stale-child-bad', 'site-csrf'),
        ])
        self.assertEqual(stats['site_api'], 2)

    def test_conditional_use_does_not_protect_site_group(self):
        hits, _, stats = self.scan('''func setup(router *web.Router, enabled bool) {
 g := router.Group("/api/site/orders")
 if enabled {
  g.Use(VisitorCSRFMiddleware())
 }
 g.POST("/bad", h.Bad)
}''')
        self.assertEqual([(h[3], h[4]) for h in hits], [('/bad', 'site-csrf')])
        self.assertEqual(stats['site_api'], 0)



class CurrentWiringTest(unittest.TestCase):
    def test_success_fragment_preserves_prefix_not_permission(self):
        rel = 'internal/module/demo/inbound/http/router.go'
        clean, mask = parse_fixture('''func setup(adminPages, api *web.Router) {
 api.SuccessFragment().Scene("write").POST("/save", h.Save)
 adminPages.SuccessFragment().POST("/logout", h.Logout)
 adminPages.SuccessFragment().POST("/save", h.Save)
}''')
        key = ('POST', rel, '/admin/logout')
        hits, used, stats = authz.scan_source(rel, clean, mask, {key:'退出'}, set())
        self.assertEqual(used, {key})
        self.assertEqual([h[3] for h in hits], ['/admin/save'])
        self.assertEqual(stats['route_group'], 1)

    def test_route_authz_requires_actual_middleware(self):
        clean, mask = parse_fixture('''func setup(pages *web.Router) {
 pages.Fragment().POST("/ok", mw.RouteAuthz(), h.Save)
 pages.POST("/fake", other.RouteAuthz(), h.Save)
 pages.POST("/nested", wrap(mw.RouteAuthz()), h.Save)
 pages.POST("/args", mw.RouteAuthz("bad"), h.Save)
 pages.POST("/missing", h.Save)
}''')
        hits, _, stats = authz.scan_source('page.go', clean, mask, {}, set())
        self.assertEqual({h[3] for h in hits}, {'/fake','/nested','/args','/missing'})
        self.assertEqual(stats['guarded'], 1)

    def test_page_guard_only_counts_matching_write_method(self):
        clean, mask = parse_fixture('''func setup(pages *web.Router) {
 pages.POST("/save", mw.PageAuthzAs("/admin/save","POST"), h.Save)
 pages.POST("/read", mw.PageAuthzAs("/admin/save","GET"), h.Save)
 pages.DELETE("/wrong", mw.PageAuthzAs("/admin/save","POST"), h.Delete)
 pages.POST("/empty", mw.PageAuthzAs("", "POST"), h.Save)
 pages.POST("/other", fake.PageAuthzAs("/admin/save","POST"), h.Save)
 pages.POST("/nested", wrap(mw.PageAuthzAs("/admin/save","POST")), h.Save)
}''')
        hits, _, stats = authz.scan_source('page.go', clean, mask, {}, set())
        self.assertEqual([h[3] for h in hits], ['/read','/empty','/other','/nested','/wrong'])
        self.assertEqual(stats['guarded'], 1)

    def test_visitor_groups_and_appended_parameter_follow_only_own_assembly(self):
        root = '''package routers
import (
 a "go_wp/internal/module/a/inbound/http"
 b "go_wp/internal/module/b/inbound/http"
 users "go_wp/internal/module/user/inbound/http"
)
func install() {
 shared := []web.Middleware{userSession(), users.VisitorCSRFMiddleware()}
 a.NewModule(a.Deps{PublicMiddleware: shared})
 b.NewModule(b.Deps{PublicMiddleware: []web.Middleware{userSession()}})
}'''
        module = '''package http
func (m *Module) Setup() {
 g := p.Router.Scene("demo").Group("/api/site/demo", m.deps.PublicMiddleware...).Group("", rateLimit()).Fragment()
 g.POST("/one", h.Add)
 setup(p.Router,m.deps.PublicMiddleware...)
}
func setup(router *web.Router, chain ...web.Middleware) {
 before := make([]web.Middleware,0,len(chain)+1)
 before = append(before, web.NoStore)
 before = append(before, chain...)
 returns := router.Group("/api/site/demo", before...).JSON().Group("/returns")
 returns.SuccessFragment().POST("/two", h.Add)
 chain = nil
 after := append(before[:0],chain...)
 missing := router.Group("/api/site/demo", after...)
 missing.POST("/missing",h.Add)
}'''
        sources = [('internal/routers/install.go', *authz.strip_comments(root))]
        sources += [('internal/module/'+key+'/inbound/http/router.go', *authz.strip_comments(module)) for key in ['a','b']]
        by_dir = authz.scoped_csrf_names(sources)
        for rel, clean, mask in sources[1:]:
            names = by_dir[authz.os.path.dirname(rel)]
            hits, _, _ = authz.scan_source(rel, clean, mask, {}, names)
            self.assertEqual([(h[3],h[4]) for h in hits],
                             [(p,'site-csrf') for p in (['/missing'] if '/a/' in rel else ['/one','/two','/missing'])])


if __name__ == '__main__':
    unittest.main()
