# T56：去 Gin，切回 Go 1.27 标准库 `net/http` 极薄底座（`pkg/web`）

- **优先级**：P3（**建议在所有公共接口稳定之后最后启动**）
- **状态**：待执行（契约已审核修订）
- **实物前置条件**（开跑前按实物核验，缺项立即报告停止）：
  - `T54-A1/A2` 已验收通过（`pkg/view/engine` 原生 `ExecuteContext(ctx, w, vars, data)` 就绪）；
  - `T45`（路由写超时、优雅停机）已落地；
  - 开跑 S0 前**先通过命令生成真实消费者清单**（`rg -l "github\.com/gin-gonic/gin" cmd/ internal/ pkg/ public/test/`），覆盖 `artifact`、`overview` 及全部模块外消费者（`cmd/*`、`internal/middleware`、`internal/routers`、`internal/templates`、`pkg/*`），绝不靠手写列表遗漏。
- **层归属与迁移原则（遵循 `AGENTS.md` 禁止双轨/兼容层）**：
  - **删除 Gin fallback / 双轨共存设计**：按 `AGENTS.md` “开发阶段不做兼容，不保留双轨实现”的铁律，**采用可编译 API 契约先行验证 + 原子切换运行时出口**，避免长期维护双套中间件/双套绑定/双套测试的复杂过渡态；
  - 权限校验仍严格由数据库 Casbin 策略（`sys_permission` / `sys_casbin_rule`）决定，路由元信息仅做声明与审计对齐，绝不替代数据库鉴权策略。

---

## 一、铁律与红线

1. **消除命名冲突（S0 第一步先写可编译 API 样例）**：
   - 协议常量统一加 `Protocol` 前缀：`ProtocolHTMLPage`、`ProtocolHTMLFragment`、`ProtocolJSON`、`ProtocolStream`；
   - 返回助手函数统一清晰命名：`web.View(...)`、`web.Block(...)`、`web.Blocks(...)`、`web.OK(...)`、`web.OKMsg(...)`、`web.Created(...)`、`web.NoContent()`、`web.WriteStream(...)`、`web.Err(...)`——彻底避免 `JSON`/`Stream` 协议常量与返回函数重名。
2. **S0 同步更新全部架构门禁与脚本扫描器**：
   - 在切换前同步升级 `scripts/check-page-endpoint-authz.py`、`scripts/check-page-view-dto.sh`、`cmd/write-contracts` 及 `public/test/architecture/*`，确保对 `pkg/web` 新形状的扫描覆盖率与原 Gin 时代 100% 等价，**绝不允许门禁静默空转或覆盖缩水**。
3. **最终验证直接与传递依赖均彻底移除 Gin**：
   - 收官时用 `go list -m all | grep gin` 验证输出为空，并新增架构门禁禁止再次引入 `github.com/gin-gonic/gin`。
4. **严禁 `git add -A`**。

---

## 二、分阶段实施清单（S0–S3，原子清晰无双轨）

### 阶段 S0：可编译 `pkg/web` 底座 + 扫描器同步（不切现有路由，先证明新 API 可编译与行为完备）
1. **新增 `pkg/web/`**（基于 Go 1.27 原生 `net/http.ServeMux`，零第三方路由框架）：
   - `router.go`：`Router`（`Group` / `Use` / `GET` / `POST` / `PUT` / `PATCH` / `DELETE` / `Handle` / `ServeHTTP` / `Routes() []RouteInfo`）；
   - `protocol.go`：`ProtocolHTMLPage`、`ProtocolHTMLFragment`、`ProtocolJSON`、`ProtocolStream`；
   - `context.go` & `result.go`：
     - `type Handler func(c *web.Ctx) web.Result`，`type Middleware func(Handler) Handler`；
     - 接收函数（Go 1.27 泛型方法，串联 `pkg/binding` + `ValidatePresence` + `Validate`）：`c.Form[Req]()`、`c.JSON[Req]()`、`c.Query[Req]()`、`c.Param(name)`；
     - 返回助手：`web.View`、`web.Block`、`web.Blocks`、`web.OK`、`web.OKMsg`、`web.Created`、`web.NoContent`、`web.WriteStream`、`web.Err`；
   - `response_writer.go`：`StatusWriter` 记录状态码与已写字节，实现 `Unwrap() http.ResponseWriter` 以原生穿透 `http.ResponseController`（`SetWriteDeadline` / `Flush` / `Hijack`）；已写出响应体后的二次错误遵循 `response.ErrHandled` 语义，绝不重写响应头。
2. **编写 `pkg/web` 完备契约测试（证明 S0 可编译且边界齐全）**：
   - 必须覆盖：**404 / 405 行为**、**路径清理与尾斜杠处理**、**鉴权/CSRF 失败按路由协议输出（局部表单不返回整页登录页）**、**SSE/下载流式响应与 `NoWriteTimeout` 穿透**、**已写出正文后的错误处理（不二次写 header/body）**、`-race` 全绿。
3. **同步升级扫描器与门禁识别规则**（让现有脚本同时准确识别新 `pkg/web` 形状）。

### 阶段 S1：基础层与横切包原子切换（`pkg/binding`、`pkg/response`、`pkg/view`、`pkg/middleware`、`internal/middleware`、`pkg/auth`、`pkg/captcha`、`pkg/reqscope`、`pkg/sitehttps`、`pkg/platform`）
- 全部改为基于 `pkg/web` / 标准 `(http.ResponseWriter, *http.Request)`，直接对接 T54 内化 Jet 的 `ExecuteContext(r.Context(), w, ...)`，删除 `ScopeCarrier` / `scope_port.go` 冗余桥接。

### 阶段 S2：按真实消费者清单完成全部业务模块、`internal/routers`、`cmd/*` 与 `public/test/**` 切换
- 逐一对照 S0 生成的完整消费者清单（包含 `artifact`、`overview`、`cmd/main.go`、`cmd/make-module`、`cmd/write-contracts`、`cmd/workbench-contracts`、`cmd/builder` 等），将全部控制器、路由装配、中间件和测试原子切到 `pkg/web`；
- 消除双轨，运行时出口唯一归口 `pkg/web.Router`。

### 阶段 S3：清除 Gin 依赖与终态全量验收
1. 运行 `go mod tidy`；
2. 核验 `go list -m all | grep -i gin` 输出为空（直接与传递依赖均已彻底移除）；
3. 新增架构测试 `TestNoGinDependency` 防止回潮；
4. 跑通全量验证：`go build ./... && go vet ./... && go test -race ./... && bash scripts/check-all.sh`，对比迁移前门禁扫描条目数确保无任何缩水。

---

## 三、定向与收尾验收命令

```bash
# S0 验收
go test -race -count=1 -v ./pkg/web/...
# S3 终态验收
! go list -m all | grep -i gin
go build ./... && go vet ./...
go test -count=1 ./public/test/architecture/...
bash scripts/check-all.sh
```

## 四、提交规范
- `S0`：`feat(web): 新增 Go 1.27 标准库 pkg/web 生命周期底座与门禁识别适配（T56-S0）`
- `S1`：`refactor(pkg): 将视图绑定响应与中间件基础层切换至 pkg/web（T56-S1）`
- `S2`：`refactor(web): 将全仓模块路由与入口原子切换至 pkg/web（T56-S2）`
- `S3`：`chore(web): 彻底移除 Gin 直接与传递依赖并锁定门禁（T56-S3）`
