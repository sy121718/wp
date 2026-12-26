# 销售与流量比较

经营概览用 business_overview，按 today、yesterday、week、month、year 选择时间。只采用对应 Ready 为真的结果。逐日趋势、站点分析或相邻周期比较用 business_analysis。

- business_analysis 的 days 为 1 至 31，默认最近 7 个完整的 UTC 自然日。endDate 指定末日，含首尾。current 与 previous 是等长相邻窗口，daily 是本期逐日数据。若包含今天，请说明当天未结束。
- orders 为按创建日统计的全部订单数。paidOrders 和 netSalesCents 采用成交口径，包含 paid、ready_to_ship、partial_shipped、shipped、reshipping、completed 状态。净销售额按主币快照扣除退款，单位为分，币种看 currency。不要根据订单总金额另算净销售额。
- salesStatus 或 trafficStatus 非 ok 时，说明该部分无法核实。changes 的 difference 是本期减上期，percent 是百分数。基数不为正时不给增长率。visitorsMetric 不一致时不比较访客变化，也不将每日访客相加当成去重人数。
- 用 Markdown 表格展示逐日趋势，首列日期，后续列均为纯数字。金额按分转换成元并在表头注明币种。不要把订单和页面浏览的共同变化说成页面带来的订单。
- 具体订单或商品明细先用 discover_capabilities，按授权操作调用 call_api。不要用分页明细推算全量排行。

## 可核验的读取入口

需要核实来源时，先查看当前账号在 orders 和 analytics 域的授权。用 call_api 发起 GET，按 from 和 to 指定 UTC 日期。订单日汇总使用 `/api/v1/orders/metrics/daily`，访问统计使用 `/api/v1/analytics/summary`。工程和站点取工作台当前选择，禁止更换范围补齐缺失数据。
