# project 模块 · 工程与站点

[工程管理](service/project.go)与[站点管理](service/site_service.go)分开。域名解析查[主机注册表](service/host_registry.go)，站点脚本与主题分别查[脚本](service/site_scripts.go)和[主题设置](service/theme_settings.go)。

[主题写入](service/theme.go)按工程与主题标记显式绑定的页面。站点应用主题后独立保存外观。更新站点外观或功能时，按受影响站点刷新[页面](../page/service/page_theme.go)和[展示实例](../presentation/service/presentation_stale.go)。配置、标记和[构建任务](../build/service/build_service.go)同事务提交，编译由后台执行。

[HTTP 路由](http/project_router.go) · [模块契约](contract/) · [后台任务](tasks/) · [后台模板](../../templates/admin/project/) · [相关测试](../../../public/test/project/feature/)

## 主题与页面的继承

1. 在「主题管理」打开一套主题，选预设或调整颜色、排版和组件样式。右侧「实时预览」默认展示「页面示意」。在「预览页面」按站点、标题和路径选择当前工程的页面，即可用尚未保存的主题设置查看整页草稿。可滚动查看、放大或切换桌面和手机宽度。
2. 在「站点管理」选择目标站点的「更换主题」。站点会复制设计值和全局区块的绑定，保留自己的移动菜单。之后编辑主题库不会直接改写站点副本。要同步设计，需再次应用并检查重建后的页面。区块绑定仍指向共享模板，修改模板内容会影响引用它的页面。
3. 在页面画布顶部打开「主题」。页面配色和按钮配色随草稿保存，单项可选「跟随站点」。页眉、页脚、公告条和弹窗可分别跟随、隐藏或换成其他模板。导入主题样式和重置设计会保留目标主题的区块绑定。
4. 同一个全局区块放在不同页面时，组件按所在页面取色。组件显式设置的样式优先于页面覆盖，页面覆盖优先于站点外观。只想改一页时，在页面中调整配色或替换模板，避免直接修改共享区块。

整页预览需要主题查看和编辑权限，以及页面列表和草稿保存权限。预览按页面所属站点编译已保存的草稿，包含页面引用的全局区块及其组件。更换页眉等绑定时，页面单独指定的设置仍然优先。预览只临时替换本次编译的站点外观，不保存主题、修改草稿或触发发布。预览内禁用脚本、链接和表单交互，依赖脚本的效果请在画布中检查。

[整页预览](../page/service/page_theme_preview.go) · [只读预览测试](../../../public/test/page/feature/theme_page_preview_test.go) · [站点应用](service/site_service.go) · [画布主题面板](../../templates/workbench/global_panel.html) · [发布时合并](../../builder/publish/theme_merge.go) · [跨页面回归测试](../../../public/test/page/feature/theme_cascade_test.go)
