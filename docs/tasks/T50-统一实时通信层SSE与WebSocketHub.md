# T50：统一实时通信层：SSE 推流与内置 WebSocket Hub（`pkg/realtime`）

- **优先级**：P2
- **状态**：待执行（契约已审核修订）
- **实物前置条件**（开跑前按实物核验）：
  - `T45` 已落地：`pkg/middleware.NoWriteTimeout` 与 `cmd/main.go` `BaseContext` 停机取消可用；
  - 先检查 `go.mod` 是否已有 WebSocket 依赖；若无则仅允许引入 `github.com/coder/websocket`。
- **层归属与首期排除项**：
  - `pkg/realtime`：纯传输与频道广播设施，严禁 `import internal/**`；
  - **首期排除项**：**消息明确定义为“变更通知”，权威业务状态一律从业务接口读取**，首期不做服务端持久化事件重放队列（慢消费者溢出时发重同步信号或断连，客户端重连后拉取业务快照即可）。

---

## 一、铁律与红线

1. **多工程（租户）与身份强制隔离**：
   - `ProjectID` 与用户身份**只能从可信请求 `context.Context` 读取，严禁信任客户端传入的频道名自行拼工程**；
   - 底层频道键统一强制带上可信工程命名空间（`p:<projectID>:<channel>`），统一作用于订阅、发布、成员查询（Presence）与 Redis 跨节点转发——**跨工程同名频道在物理上互不可见**。
2. **背压与最终一致性契约**：
   - 每个订阅者缓冲队列有明确上限；慢消费者溢出时绝不阻塞广播器，而是向该连接发送标准 `resync` 通知帧（或主动关闭连接），由客户端重连后向业务接口拉取权威快照恢复最终状态。
3. **Redis 跨节点桥防回环去重**：
   - 每个 `Hub` 实例生成唯一 `nodeID`；发布到 Redis Pub/Sub 时信封携带 `originNodeID`，收到 `originNodeID == self.nodeID` 的消息直接丢弃，**杜绝本机发布再被 Redis 转发回本机造成重复推送**。
4. **权限撤销后的连接处置**：
   - 提供 `Hub.KickUser(projectID, userID)` 与 `Hub.RevokeChannel(projectID, userID, channel)`，用户被禁用、登出或角色权限撤销时可主动切断其在途实时连接。
5. **严禁 `git add -A`**。

---

## 二、具体实施清单

### 任务 1：多工程隔离频道 Hub 与防回环 Redis 桥（`pkg/realtime/hub.go`、`redis_broker.go`）
- 频道模型：公开 / 私密 / Presence 频道，统一经 `Authorizer(ctx, scope, channel)` 鉴权；
- 实现 `Publish`、`Subscribe`（带背压溢出策略）、`Members`、`KickUser`、`RevokeChannel`、`Close()`；
- 可选 Redis Pub/Sub 桥：携带 `originNodeID` 去重，单机模式零 Redis 依赖。

### 任务 2：SSE 传输与 HTMX 4 实测对接（`pkg/realtime/sse.go`）
- 标准 `http.Handler`（挂载时配合 `middleware.NoWriteTimeout`），设置 `text/event-stream`、`no-cache`、`X-Accel-Buffering: no`、15s 心跳、断连自动退订；
- `PublishHTML(ctx, projectID, channel, eventName, htmlFragment)` 供 HTMX 4 SSE 局部更新 DOM。

### 任务 3：内置 WebSocket Hub（`pkg/realtime/ws.go`）
- 支持频道订阅/退订、心跳 Ping/Pong、单帧字节上限、严格 Origin 校验（防 CSWSH）。

### 任务 4：必测故障、安全与浏览器场景
- **跨工程隔离**：工程 A 与工程 B 订阅同名频道，互相发布绝对不可见；
- **背压与重连恢复**：慢消费者触发溢出收到 `resync`/断连，重连后恢复最新状态；
- **Redis 桥防回环**：双 Hub 实例经 Redis（或内存 Pub/Sub 替身）互通，本机消息只收 1 次、对端收到 1 次；
- **权限撤销踢线**：调用 `KickUser` / `RevokeChannel` 后在途连接立即关闭并不再收到后续消息；
- **真实浏览器验收**：验证 HTMX 4 SSE 扩展在真实浏览器中接收服务端推送并局部更新 DOM；
- `-race` 零竞态、停机 `Close()` 零 goroutine 泄漏。

---

## 三、定向验收命令

```bash
go test -race -count=1 -v ./pkg/realtime/...
go build ./... && go vet ./... && go test -count=1 ./public/test/architecture/...
```

## 四、提交规范
`feat(realtime): 新增多工程隔离频道广播与 SSE/WebSocket 实时通信层（T50）`
