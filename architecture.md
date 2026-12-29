# go_wp 架构概览

本文记录系统拓扑、核心概念和部署前提。全仓边界见 [AGENTS.md](AGENTS.md)，装配与依赖见[模块索引](internal/module/CLAUDE.md)和[平台包说明](pkg/CLAUDE.md)。

## 一句话

控制面负责编辑、构建与发布。访问面按 Host 定位站点，普通页面使用不可变的静态产物，实时交互走独立业务入口。

## 技术栈

Go 1.27 · `pkg/web` · 内化 Jet · PostgreSQL（RLS 与分区）· Redis · 原生 HTML / CSS / TypeScript · Casbin。模块和请求路径参见 [框架入口索引](docs/framework-contracts.md)。

## 拓扑

```text
cmd/                    进程入口
  └─ internal/routers/           平台装配 + 显式服务构造、契约接线与生命周期
       ├─ internal/module/*        Service 内部组合 Model，HTTP 接收成品服务，跨模块经 contract
       ├─ internal/templates       Jet 前端层（壳、片段、静态资产）
       ├─ pkg/view                 公共上下文与渲染接线 → jet 适配 → engine 执行
       ├─ internal/middleware      全局链 + 鉴权 + 访问面守卫
       └─ internal/builder/publish 发布适配层 → pkg/publish 内核 + pkg/builder 编译

普通页面 GET → 站点发布空间 → PublicationStore 已激活的文件
访客业务请求 → 站点归属上下文 → 已注册的模块端点
```

## 模块入口与生命周期

[主路由](internal/routers/modules.go)用 `ModuleManifests()` 确定模块与挂载顺序。模块在本地 `http` 包的 `Deps` 中声明所需契约。[接线生成器](internal/tools/modulewire/)在编译前按 Go 类型解析依赖，输出[静态 Go 代码](internal/routers/wiring_gen.go)。构造顺序由依赖决定，挂载顺序由主路由决定。

[启动阶段](internal/routers/routes.go)由生成代码统一调用每个模块的构造函数。特殊参数可以用 `provideXxx` 补充，模块建好后可以用 `readyXxx` 初始化。组合根按需保留有类型的实例引用，供[晚接](internal/routers/links.go)和生命周期管理复用。所有模块按主路由清单调用 `Setup`，路由和后台任务共用同一个实例。详见[模块接入指南](docs/guide/modules.md)。

模块的 `http/` 放路由和控制器，`tasks/` 与它同级，按需创建。开放 API 先建好鉴权网关，再由各模块 `Setup` 挂路由，最后汇总接口发现信息。任务由组合根收集，启动和停止由[后台任务管理](internal/routers/background_tasks.go)负责。

## 核心概念

| 对象 | 作用 |
|---|---|
| Project / Site | 工程承载业务数据，同一工程的前台站点各有域名、外观、导航和发布空间 |
| Page / Blueprint | 手工页面从蓝图初始化后独立编辑 |
| PresentationInstance / ContentTemplate | 内容实体和展示模板在构建时生成站点中的展示实例 |
| DocumentSnapshot | 编译时解析出的完整文档快照 |
| Artifact | 发布后保持不变的 HTML、内容寻址资源和清单 |
| 后台页面 | 控制面实时渲染整页与局部界面 |
| 访客业务端点 | 数据请求和实时业务区域按具体消费者处理，与普通整页的静态路径分开 |

## 响应协议

见 [AGENTS.md](AGENTS.md)「响应协议」「架构不变量 1」。后台局部交互、访客固定业务区域与已退役的任意文档片段出口有不同边界。

## 部署形态：单实例（首发基线，非多实例目标）

当前首发仅支持单进程部署；**水平多实例扩展不在首发目标范围内**。提到 2 个实例前，下表四处必须先改造，否则故障是「部分访客 404 / 限流额度 N 倍」且**不报错**。

| 组件 | 实现 | 多实例后果 |
|---|---|---|
| `ArtifactStore` | `publish.LocalStore`（本地磁盘） | A 发布的产物在 B 磁盘上不存在 → 404 |
| `PublicationStore` | `publish.LocalPublicationStore`（本地符号链接） | 激活状态不共享 → 同一 URL 指向不同版本 |
| 限流 | 进程内令牌桶 | 额度变 N 倍；重启清零 |
| 组件 schema 快照 | 进程内 `sync.Once` | 各实例 schema 可能不同，直到重启 |

改造方向：产物与激活状态换对象存储 + DB/Redis，限流换 Redis 令牌桶，schema 按 `Assembly.Fingerprint` 缓存。
备份与恢复（含 `restore.sh --drill` 真恢复演练）见 [scripts/README.md](scripts/README.md)。
