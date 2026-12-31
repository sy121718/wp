# presentation 模块 · 展示实例与站点表单

从[实例管理](service/presentation_instance.go)查内容与模板的关联，再查[发布前检查](service/presentation_publication_check.go)、[发布](service/presentation_publish.go)和[回执](service/presentation_publish_receipts.go)。表单提交另查[收件箱](service/site_form_inbox.go)和[通知](service/site_form_notification.go)。

[HTTP 路由](http/presentation_router.go) · [模块契约](contract/) · [后台任务](tasks/) · [相关测试](../../../public/test/presentation/feature/)

## 详情页发布体检

新建发布、单项或批量重建、地址变更和后台重建在[逐语种编译](service/presentation_render.go)时，对本次生成的 HTML 进行[离线检查](service/presentation_performance.go)。商品、文章等详情使用与普通页面相同的[成品和资源规则](../page/README.md#页面体检与发布条件)。各语种独立检查，不启动浏览器。预览、恢复已有版本和重放访问面回执不会重新检测旧产物。

检查在提交事务和路径锁之前执行。必要资源缺失或无效返回 409，无法完成检查或报告异常返回 503。任何语种失败都会阻止本次提交中的其他语种和批量目标激活。错误附带语种和站内路径，不附带页面正文或底层错误。修复后可重新发布。
