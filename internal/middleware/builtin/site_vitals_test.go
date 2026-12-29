package builtin

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go_wp/pkg/web"
)

func TestSiteVitalVersionOnlyPinnedPublicHTML(t *testing.T) {
	for _, name := range []string{"page", "private", "unknown", "blocked", "asset", "root", "missing", "other", "unresolved"} {
		t.Run(name, func(t *testing.T) {
			r := web.New(nil)
			r.GET("/{path...}", func(c *web.Ctx) {
				target := siteTarget{dir: "/artifacts/example", file: "/artifacts/example/index.html"}
				switch name {
				case "private":
					c.PrivateNoStore()
				case "blocked":
					target.blocked = true
				case "asset":
					target.asset = true
				case "root":
					target.dir = ""
				case "missing":
					target.file = ""
				case "other":
					target.file = "/artifacts/example/manifest.json"
				}
				if name != "unresolved" {
					c.Set(siteTargetKey, target)
				}
				if name != "unknown" {
					c.Set(SiteProjectIDKey, "p")
					c.Set(SiteIDKey, "s")
				}
				c.Header().Add("Server-Timing", "edge;dur=1")
				SetSiteVitalVersion(c, func(project, site, path, hash string) string {
					if name != "page" || project != "p" || site != "s" || path != "/site/%E9%A1%B5/" || hash != "example" {
						t.Fatalf("不应签发 %s %s %s %s", project, site, path, hash)
					}
					return "signed"
				})
				c.WriteHeader(http.StatusOK)
			})
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest("GET", "/site/%E9%A1%B5/?a=b", nil))
			headers := rec.Header().Values("Server-Timing")
			if len(headers) == 0 || headers[0] != "edge;dur=1" ||
				(name == "page" && (len(headers) != 2 || headers[1] != `gwpub;desc="signed"`)) ||
				(name != "page" && len(headers) != 1) {
				t.Fatalf("意外的计时信息 %+v", headers)
			}
		})
	}
}
