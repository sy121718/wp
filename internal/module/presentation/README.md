# presentation 模块 · 展示实例与站点表单

从[实例管理](service/presentation_instance.go)查内容与模板的关联，再查[发布前检查](service/presentation_publication_check.go)、[发布](service/presentation_publish.go)和[回执](service/presentation_publish_receipts.go)。表单提交另查[收件箱](service/site_form_inbox.go)和[通知](service/site_form_notification.go)。

[HTTP 路由](http/presentation_router.go) · [模块契约](contract/) · [后台任务](tasks/) · [相关测试](../../../public/test/presentation/feature/)

## 详情页发布体检

新建发布、单项或批量重建、地址变更和后台重建在[逐语种编译](service/presentation_publish.go)时，对本次生成的 HTML 执行[移动端体检](service/presentation_performance.go)。[四项门槛和临界复检规则](../page/README.md#页面体检与发布条件)与画布共用。每个语种独立实测，GEO 仅给建议。预览、恢复已有版本和重放访问面回执不会重新检测旧产物。

检测发生在提交事务和路径锁之前。任一语种低分或缺少必要资源时返回 409，检测器忙、超时或报告无效时返回 503。失败不会激活本次提交中的任何语种或批量目标。发布历史保留失败语种与路径，有报告时附分类分。修复内容、模板或检测环境后重新发起发布。

每个语种至少启动一次隔离浏览器。大批量任务需按目标数、语种数和复检次数预留时间，避免与构建或压测争用 CPU。后台执行环境也需要安装[检测器依赖](../../../pkg/lighthouse/measure.go)。
