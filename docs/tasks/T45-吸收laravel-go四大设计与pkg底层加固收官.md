# T45：吸收 `laravel/go` 四大设计与 `pkg/` 底层加固收官（✅ 已完成）

- **状态**：✅ 已完成并经 `-race` 并发验证
- **目标**：对标官方 `laravel/go`（`go.laravel.com`）底层机制，一次性修复 `pkg/` 现有缓存并发/限流绕过/CSRF 提前解析等隐患，将后台会话鉴权 3 次串行 Redis 往返合并为单次 `MGet`，并落地可控时钟、请求级记忆化、编译期防拼写指针校验与内存测试替身。

## 一、底层 Bug 修复与安全/性能加固

1. **`pkg/cache` 并发隔离、防共享内存污染与 `KeepTTL` 修复**
   - 修复 `SetJSONKeepTTLIfExists`：`SET ... XX KEEPTTL` 未命中返回 `redis.Nil` 时正确返回 `(false, nil)` 而非报错，命中直接返回 `(true, nil)`，省去多余的 `EXISTS` 网络往返；
   - 修复 `RememberJSON`：采用 `DoChan` + `context.WithoutCancel(ctx)`（配 30s 回源上限）做取消隔离——首个请求断连只退自己，绝不连坐同键等待的其他正常请求；`singleflight` 内部仅传递序列化后的 `[]byte`，各并发调用方独立反序列化出自有副本，根除共享 slice/map/pointer 的数据竞争；`addTTLJitter` 升级为无全局锁的 `math/rand/v2.Int64N`；
   - 新增 `MGetBytes(ctx, keys...)` 批量单次往返原语。
2. **`pkg/middleware/body_limit.go` 堵死伪造 `multipart` 绕过上限漏洞**
   - 无论 `ContentLength` 正负，只要 `Request.Body != nil` 一律套 `http.MaxBytesReader`；
   - 移除凭客户端 `Content-Type: multipart/form-data` 放宽至 `uploadBodyLimit` 的逻辑；新增与 `view.HTMLFragment` 同构的显式路由标记中间件 `AllowUploadBody`（经 `c.HandlerNames()` 识别），并在 `media_router.go` 的 `POST /upload`、`POST /replace` 显式挂载。
3. **`pkg/middleware/csrf.go` 防止无 Token 非表单请求提前解析 32MB 请求体**
   - 未携带 `X-CSRF-Token` 请求头时，仅当 `mime.ParseMediaType` 确认为表单编码才读取 `c.PostForm("csrf_token")`，JSON 等非表单请求直接 403 拒绝、零请求体读取。
4. **`pkg/auth` + `pkg/middleware/auth.go` 会话鉴权单次 `MGet` 提速（3 RTT → 1 RTT）**
   - HMAC 签名的 `CookieSession` 携带 `UserID`（登录入口已同步写入）；新增 `auth.VerifyCookieSession`，在单次 `MGet` 内同时取回 `session:sid`、`user:blocked`、`user:session` 完成三重核验，未带 `UserID` 的旧 Cookie 自动兼容回退。
5. **清理全仓零引用死包 `pkg/scaffold/`**，并同步更新 `presentation_owner_test.go` 的 `allowedPkgDirs`。

## 二、吸收自 `laravel/go` 的四大开发与测试底座

1. **`pkg/clock`（可控业务时钟，对标 `date.Now(ctx)`）**
   - `clock.Now(ctx)` / `Since` / `Until` / `IsPast`：未注入假时钟时零配置回退 `time.Now()`；测试用 `clock.WithFixed` 或 `clock.NewFake(start)`（`Advance` / `Set`）毫秒级验证过期与时间窗口。
2. **`pkg/reqscope`（请求级记忆化 + 环死锁检测，对标 `laravel.Once` / `OnceFor`）**
   - 平台入口 `internal/routers/platform.go` 已全局挂载 `reqscope.Middleware()`；
   - `reqscope.Once[T]` / `OnceFor[K, T]` 保证同请求工作单元内只查一次，带单等待方取消隔离、panic 自动遗忘与调用链重入环检测；无 scope 单测自动退化直调。
3. **`pkg/validate/check.go`（零反射字段指针校验组合子，对标 `validation.For(&f.Field, ...)`）**
   - 提供 `Check`、`When`、`RequireString`、`MaxRunes`、`MinRunes`、`Between`、`Positive`、`OneOf`、`Each`：字段改名编译期即报错，直接返回业务 `facing` 错误事实，无缝接入 `pkg/view.OnScene`；`cmd/make-module` 生成模板已同步示范。
4. **三大子系统内存测试替身（对标 `*test` 家族，测试免外部 Redis/Asynq/SMTP）**
   - `cache.UseMemory(t)`：纯内存带 TTL 缓存替身；
   - `queue.UseMemory(t)`：补齐 `pkg/queue` 注册表并发锁，支持记录入队载荷、`Count(taskType)` 与 `Drain(ctx)` 同步触发处理器；
   - `mailer.NewMemorySender()` / `Provider: "memory"`：并发安全捕获已发邮件快照。
