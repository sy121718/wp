# T25 · 梳理其余 11 对 service 层与 12 对 inbound 层的互相依赖

- **优先级**：P2　**工作量**：L（S ≤ 半天，M 1–3 天，L > 3 天）　**批次**：批3
- **前置依赖**：T24
- **并行性**：按模块对并行

## 背景与证据

service 层共 **14 对**直接互相依赖，T23/T24 处理 4 对（contenttemplate↔project、navigation↔page、navigation↔presentation、page↔publication 的一侧）；
剩下的还有 block↔contenttemplate、block↔page、block↔presentation、comment↔product、content↔product、contenttemplate↔page、contenttemplate↔presentation、inventory↔product、page↔product、presentation↔product。
inbound 层另有 **12 对**（含 `order↔user`、`block↔project`、`content↔contenttemplate`、`page↔project` 等）。全量：[data/mutual-dependency-pairs.tsv](data/mutual-dependency-pairs.tsv)。

其中 block/contenttemplate 与 page/presentation 的几对多半是「引用扫描」（`ListBlockSourceRefs`、`FindPagesByDependency`）。

## 做什么

1. 对每一对，读两个方向各自**调用了什么**（tsv 里列出了涉及的包；用 `tools/audit-ifaceusage` 查方法级调用）。
2. 判断哪个方向是「真依赖」，哪个方向只是「通知/查询」：
   - 通知类（"我变了请你失效/重建"）→ 走已有的 `publish.Fanout`（`page`、`presentation` 已通过 `fanout.Register`/`SetRebuilder` 登记，`page_router.go:164-170`），**不要再直连**。
   - 引用查询类（"谁引用了我"）→ 由被引用方提供**只读窄接口**，引用方不要再反向依赖。
3. 把结论写成一张表（每对：保留哪个方向、另一个方向怎么改、涉及的方法），**先评审再动手**；评审通过后拆成每对一个提交。
4. inbound 层的互相依赖多半只是页面互相跳转需要对方的 DTO/契约，评估后若不影响 service 层可以暂缓，写明理由。

## 涉及文件

- 视结论而定

## 验收（全部满足才算完成）

- 提交 1（评审表）：`docs/archive/tasks/` 下新增 `T25-评审表.md`，覆盖全部 11+12 对。
- 动手后：`mutual_pairs.service` 对数 **≤5**。

## 注意

- 22 条「可选边」的方向由业务负责人拍板，不要由实现者自行决定。

## 待负责人决定（实现者不要自行决定）

每一对该保留哪个方向？（评审表里逐对确认）

---
通用要求见 [README.md](README.md)。
