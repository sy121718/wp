# artifact 模块 · 构建产物与回收

[产物服务](service/artifact_service.go)提供内容哈希与缺失译文查询。[产物记录](service/artifact_record.go)负责详情和过期页面查询，回收时按 `ListGCCandidates`、`GarbageCollectContentObjects` 跟踪候选与清理过程。

[HTTP 路由](inbound/http/artifact_router.go) · [模块契约](contract/) · [相关测试](../../../public/test/artifact/feature/)
