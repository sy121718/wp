# 插件/private-motion-2.1.0.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`5b800014e71092728661e76c8140511d79c9efdf492acc84c6564754ef28d0d3`
- 原始资料整包 SHA-256：`5b800014e71092728661e76c8140511d79c9efdf492acc84c6564754ef28d0d3`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`traffic-builder`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/private-motion-2.1.0.zip-5b800014e710`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/private-motion-2.1.0.zip-5b800014e710.jsonl`
- 解析状态：解析完成

## 覆盖

本级 7 个文件，80,580 字节；文本 7 个，80,580 字节，2,384 行；二进制 0 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `private-motion/private-motion.php`：Private Motion 私人动画组件；版本 `2.1.0`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `builder`：98 次；定位：`private-motion/assets/private-motion.css`、`private-motion/assets/private-motion.js`、`private-motion/includes/style-controls.php`、`private-motion/private-motion.php`、`private-motion/widgets/acf-block-widget.php`

## 接口与持久化索引

- `hooks`：7 个不同字面量/标识符；示例 `acf/init`、`elementor/editor/after_enqueue_styles`、`elementor/element/after_section_end`、`elementor/preview/enqueue_styles`、`elementor/widgets/register`、`init`、`wp_enqueue_scripts`
- `routes`：0 个不同字面量/标识符；示例 
- `classes`：2 个不同字面量/标识符；示例 `IPI_ACF_Block_Widget`、`Scroll_Reveal_Widget`
- `functions`：22 个不同字面量/标识符；示例 `bindGlow`、`bindReel`、`bindTilt`、`cell`、`col_labels`、`field_options`、`gate_open`、`get_categories`、`get_icon`、`get_keywords`、`get_name`、`get_title`、`init`、`normalize_rows`、`private_motion_asset_ver`、`private_motion_style_controls`、`read_field`、`register_controls`、`render`、`resolve_target`
- `options`：2 个不同字面量/标识符；示例 `options_`、`options_ipi_termimg`
- `tables`：0 个不同字面量/标识符；示例 

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口


## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
