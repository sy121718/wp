# 站群共享正式迁移任务账

基线4362077ad；各brief最多3次运行；只读勘察与后续实施分别记账。无todo_write挂载，以本文件维护任务。

- [x] 试点差异核查：pilot-diff，运行1/3，只读通过Lead初核。
- [x] 归属基础核查：ownership-seam，运行1/3，只读通过Lead初核。
- [x] 用户确认归属替换、撤权行为、关联依赖范围。
- [x] A 订单/退货正式迁入：运行1/3，Lead验收通过并已逐域提交；19文件+390/-85。内部423项及feature301项（含6浏览器）通过，0用例跳过；race2项通过，基线与去锁后检查overlay均红灯，Lead已回读JSON计数及红绿日志。Lead已读生产diff/锁后用例，独立dto/http/service定向退出0；order-acceptance独立审查无确认缺陷。独占PG/Redis已关闭。
- [x] B 公开搜索正式迁入：运行2/3，Lead验收通过并已逐域提交；17文件+439/-41。内部三域包及content feature完成，搜索真实浏览器通过；文章历史浏览器1项未启用不计通过。独立search-acceptance无确认缺陷；补空集不调用与站点/语言结果断言后Lead最终3项+3子场景通过，wp check/diff check通过。review工具故障已独立审查补位。隔离PG已关闭，应用过滤已验，非BYPASSRLS角色证明不在本批。
- [x] C 主体基础契约冻结：设计运行1/3，已收敛五表最小模型；取消资源注册表/依赖图/manifest/obligation镜像。规则更新3d073b043；首批搜索1c010e36f、订单fc4376bb4已提交。
- [x] C1 独立主体作用域：dbcb389a8已提交。subject-scope运行3/3后独立审查确认3缺陷，Lead按R8修复ConnPool承载/PreparedStmtTX递归解包、Match及失败零值；scope-review运行3/3正式回归与独占真实PG全通过，Lead定向再验通过。默认PG初始化1项未运行不计通过，外部手工commit不跟踪。
- [x] C2-S 五表与RLS：subject-schema运行2/3，Lead验收通过；真实随机非超非BYPASS角色与两顺序锁并发、完整Apply通过，checker只读与目录仅entities边界回读；foundation-review两轮无确认缺陷。新增be_lock_scope advisory统一锁，不扩大UPDATE策略。
- [x] C2-A 身份与强审计：subject-admin运行2/3，Lead验收通过；6文件复用QuerySummary，真实PG强审计失败/23514回滚/账号锁/摘要/旧审计兼容通过；治理专用401/403修复已J真实HTTP验证。
- [x] C2-B 主体授权后端：ownership-seam实施运行2/3，9551514bd代码提交（README另文档提交）。8项B测试及J HTTP真实PG通过；补第二项审计失败全回滚/两条完整摘要/真实ProjectPorts通过；backend-review无确认缺陷。五表/RLS3907e42bd、admin强审计9cf8454ae已提交。
- [x] C2-J 治理页面与装配：subject-ui运行2/3，373ac7d08已提交，13文件；独立审查发现枚举双语缺陷已返修并复核关闭。11顶层PASS/0skip含真实Chrome三视口，80次双语Jet渲染；Lead读代码/日志/截图并build/wp check。Lead无PG复跑枚举用例被环境守卫跳过，不计独立动态通过；菜单仅源码可达、登录为测试actor，未冒称真实会话。
- [ ] D1 主体文章/源分类/正文画布：shared-article，运行3/3（进行中，前两轮clean hand_back零编辑）；批准providers.go保存真实模块实例、workbench_page_error_test.go同步必要测试桩，cap63（原58+5，含两content旧接口桩、基础be_*收尾提前至fk阶段以供block comment策略依赖；错误文件纠正content_enums.go），A独占providers/links/wire至验收；旧工程入口显式排除subject行，媒体/译文/发布后置且非法引用拒绝。
- [ ] D2 主体媒体/译文/完整闭包与单站确认：依赖D1，运行0/3；复用真实快照并纠正旧revision列语义，不造版本仓。
- [ ] D3 商品共享原稿及依赖：运行0/3；未从总体任务删除，需D1基础后冻结交易消费者边界。
- [ ] E 仓储采购履约迁移：依赖C与订单事务端口冻结；运行0/3。
- [ ] F 正式逐站应用、分类发布与撤回：依赖D；运行0/3。
- [ ] G 客户评论经营隔离：依赖C；运行0/3。
- [ ] H 联合验收、图谱更新、逐域提交与交接：不得将已有试点验收当本轮验收。

## 决策记录
主体拥有共享资源与原稿依赖；经营按工程＋站点隔离；显式四能力授权；撤权保留发布快照，禁新增并受控结清。禁止跨主体、历史自动归并、业务库切换及无消费者试点包迁入。
