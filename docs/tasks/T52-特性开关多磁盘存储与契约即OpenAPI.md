# T52：特性开关（`pkg/feature`）、多磁盘存储（`pkg/storage`）与契约即 OpenAPI（`pkg/openapi`）

- **优先级**：P2（**52A / 52B / 52C 三个独立能力分阶段验收、独立提交，可并行**）
- **状态**：待执行（契约已审核修订）
- **实物前置条件**（开跑前按实物核验，缺项立即报告停止）：
  - `52A`：依赖 `T46` 已落地（`pkg/cache.LocalCache` 可编译且 `go test ./pkg/cache/...` 通过）与 `pkg/clock`；
  - `52B`：依赖现有 `pkg/upload`（先核查现有 `pkg/upload/provider` 实际驱动清单，当前仓库为 `local` / `qiniu` 等，禁止假设存在未实现的 S3/OSS 驱动）；
  - `52C`：依赖现有 `pkg/response`（核对真实响应信封 `{code, message, data}` 与状态码映射）。
- **层归属与首期排除项**：
  - 三个包均属 `pkg/` 基础设施，严禁 `import internal/**`；
  - **首期排除项**：`52B` 明确声明支持驱动清单与各驱动能力边界（不支持签名 URL 的驱动显式返回 `ErrUnsupported`），不强行补齐所有云厂商 SDK；`52C` 首期仅生成 OpenAPI 3.1 JSON 与校验一致性测试，不做交互式在线调试台 UI。

---

## 一、铁律与红线

1. **零新增第三方依赖**：`go.mod` / `go.sum` 零改动。
2. **纠正 `safepath` 复用前提**：现有 `pkg/safepath` 仅负责站内返回 URL 校验，**严禁**拿它当磁盘文件路径安全校验！`pkg/storage` 必须单独实现严格的磁盘 key 校验与根目录约束（拒绝绝对路径、拒绝 `..` 与 `\x00`、对最终落盘路径校验 `filepath.EvalSymlinks` 仍在 `rootDir` 内防符号链接逃逸，并用 `os.OpenRoot` / Go 1.24+ 根目录安全文件 API 兜底）。
3. **数据库接入（空库 vs 已有库，仅 52A）**：
   - 空库：经 `public/schema/tables/sys_features.sql` 全量 `schema.Apply` 验证；
   - 已有库：先运行 `scripts/schema-adopt.sh` 核验仅新增 `sys_features`，执行建表 DDL 后再登记水位。
4. **严禁 `git add -A`**。

---

## 二、分阶段实施清单

### 阶段 52A：工程与用户级特性开关（`pkg/feature/`）
1. **表结构**：`public/schema/tables/sys_features.sql`（`id`、`name`、`project_id`、`user_id`、`scope_type`：`global`/`project`/`project_user`、`enabled bool`、`rollout_pct smallint`、`payload jsonb`、`update_time`；唯一键 `(name, scope_type, project_id, user_id)`）。
2. **明确判定与覆盖契约**（`pkg/feature/feature.go`）：
   - 组合身份结构：`type Scope struct { ProjectID string; UserID string; BucketKey string }`；
   - **明确优先级与 `false` 显式覆盖**：`project_user` > `project` > `global`；若高优先级存在显式记录且 `enabled == false`，**必须立即返回 `false`（显式关闭覆盖低优先级开启）**，不得穿透回退到 `global=true`；
   - **确定性分桶主体**：当 `rollout_pct` 在 `(0, 100)` 时，基于固定种子 `fnv64a(name + ":" + projectID + ":" + bucketSubject) % 100 < rollout_pct`（`bucketSubject` 优先 `BucketKey`，否则 `UserID`，均为空则 `ProjectID`），同一身份在任意进程重启后结果 100% 稳定；
   - 内置 `cache.LocalCache`（SWR + 短 TTL）与 `NewMemoryManager()` 内存替身。
3. **必测场景**：同身份分桶跨重启稳定；跨工程严格隔离；`project_user=false` 覆盖 `project=true`/`global=true`；`0%`/`100%` 边界；`-race` 全绿。

### 阶段 52B：统一多磁盘文件存储（`pkg/storage/`）
1. **严格磁盘 Key 与根路径安全契约**（`pkg/storage/key.go`）：
   - `ValidateKey(key string) (string, error)`：仅允许相对 POSIX 风格逻辑键，拒绝前导 `/`、驱动器盘符、`..` 段、反斜杠、控制字符与空段；
   - `local` 驱动强制限定在 `rootDir` 内，优先使用 Go 标准库 `os.Root`（Go 1.24+），从内核层彻底杜绝符号链接逃逸与路径穿越。
2. **驱动能力声明与现有驱动清单**（`pkg/storage/storage.go`、`local.go`、`memory.go`）：
   - 统一 `Disk` 接口：`Put`、`Get`、`Exists`、`Delete`、`Stat`、`SignedURL`（以及 `Capabilities() Capabilities` 显式声明 `SupportsSignedURL`、`SupportsStreaming` 等能力，不支持的能力返回 `ErrUnsupported`）；
   - 盘点现有 `pkg/upload/provider` 实际驱动（`local` / `qiniu` 等），为 `local` 与 `memory` 提供完整实现，并为现有远程驱动（如 `qiniu`）明确列出适配封装或能力边界，不空许未实现的 S3/OSS 驱动。
3. **必测契约与安全场景（`pkg/storage/storage_test.go`）**：
   - 统一驱动契约测试套件（同时跑 `memory` 与 `local`）；
   - 路径穿越（`../etc/passwd`）、绝对路径（`/tmp/x`）、符号链接指向 `rootDir` 外部的读写删全部被硬拒绝；`-race` 全绿。

### 阶段 52C：Go 1.27 泛型契约即 OpenAPI 3.1（`pkg/openapi/`）
1. **对齐真实响应协议**（`pkg/openapi/spec.go`、`reflect.go`）：
   - 自动将响应类型包装为仓库真实的 JSON 信封 `{code: int, message: string, data: Resp}`（对照 `pkg/response` 真实字段名与类型）；
   - 显式声明真实 HTTP 状态码映射（`200`/`201`、`400`/`422`、`401`、`403`、`404`、`409`、`429`、`500`）与参数位置（`path` / `query` / `form` / `json`）；
   - 解析 `json` / `form` / `query` / `validate` / `binding` tag（`required`/`omitempty`/`min`/`max`/`oneof`/`email`）。
2. **必测契约对齐场景（`pkg/openapi/spec_test.go`）**：
   - 抽样真实业务 DTO 与真实 `response.Success` / `response.Error` 序列化输出对比，验证生成的 OpenAPI 3.1 JSON 中字段名、必填项、信封结构、状态码与真实响应 100% 一致。

---

## 三、定向验收命令

```bash
go test -race -count=1 -v ./pkg/feature/... ./public/schema/...   # 52A
go test -race -count=1 -v ./pkg/storage/...                       # 52B
go test -race -count=1 -v ./pkg/openapi/...                       # 52C
go build ./... && go vet ./... && go test -count=1 ./public/test/architecture/...
```

## 四、提交规范
- `52A`：`feat(feature): 新增工程与用户级特性开关及显式覆盖分桶契约（T52-A）`
- `52B`：`feat(storage): 新增防逃逸多磁盘存储抽象与驱动契约测试（T52-B）`
- `52C`：`feat(openapi): 新增对齐真实响应信封的 Go 1.27 泛型 OpenAPI 3.1 生成器（T52-C）`
