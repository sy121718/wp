# 插件/flamingo-2.6.4.zip

本文件由只读静态解析器生成。特征是定位依据，不能替代业务语义、隔离、并发或运行时验证。

- 实际解析输入 SHA-256：`ac2741003edd2a3ec2cd1c99b8c51e4dbe1abedfe3ea2fa4429a2bbf0d761668`
- 原始资料整包 SHA-256：`ac2741003edd2a3ec2cd1c99b8c51e4dbe1abedfe3ea2fa4429a2bbf0d761668`
- 输入来源核验：`original`
- 分类：zip
- 业务域（文件名初筛，需专项按源码核实）：`traffic-builder`
- 临时展开目录：`/tmp/gowp-plugin-research/sources/flamingo-2.6.4.zip-ac2741003edd`
- 逐文件证据：`/tmp/gowp-plugin-research/evidence/flamingo-2.6.4.zip-ac2741003edd.jsonl`
- 解析状态：解析完成

## 覆盖

本级 26 个文件，110,660 字节；文本 26 个，110,660 字节，4,182 行；二进制 0 个。嵌套归档单独登记，不把二进制字节称为源码。

## 实际插件入口

- `flamingo/flamingo.php`：Flamingo；版本 `2.6.4`

## 业务特征及定位

下列次数是源码文本匹配次数，包含测试、翻译或第三方依赖，不能作为已实现功能计数。

- `forms_leads_chat`：580 次；定位：`flamingo/admin/admin.php`、`flamingo/admin/edit-contact-form.php`、`flamingo/admin/edit-inbound-form.php`、`flamingo/admin/includes/admin-functions.php`、`flamingo/admin/includes/class-contacts-list-table.php`

## 接口与持久化索引

- `hooks`：32 个不同字面量/标识符；示例 `activate_`、`admin_enqueue_scripts`、`admin_init`、`admin_menu`、`flamingo_add_contact`、`flamingo_add_inbound`、`flamingo_admin_updated_message`、`flamingo_contact_csv_class`、`flamingo_csv_field_prefix`、`flamingo_csv_quotation`、`flamingo_csv_value_separator`、`flamingo_hourly_cron_job`、`flamingo_htmlize`、`flamingo_inbound_csv_class`、`flamingo_init`、`flamingo_map_meta_cap`、`init`、`load-`、`manage_`、`manage_flamingo_contact_posts_columns`
- `routes`：0 个不同字面量/标识符；示例 
- `classes`：8 个不同字面量/标识符；示例 `Flamingo_CSV`、`Flamingo_Contact`、`Flamingo_Contact_CSV`、`Flamingo_Contacts_List_Table`、`Flamingo_Inbound_CSV`、`Flamingo_Inbound_Message`、`Flamingo_Inbound_Messages_List_Table`、`definition`
- `functions`：84 个不同字面量/标识符；示例 `__construct`、`__get`、`add`、`akismet_submit_ham`、`akismet_submit_spam`、`column_cb`、`column_channel`、`column_date`、`column_default`、`column_email`、`column_from`、`column_full_name`、`column_history`、`column_last_contacted`、`column_subject`、`column_tags`、`count`、`define_columns`、`delete`、`extra_tablenav`
- `options`：1 个不同字面量/标识符；示例 `blog_charset`
- `tables`：0 个不同字面量/标识符；示例 

完整列表与每个标识符所属文件在逐文件 JSONL 证据中；不记录选项值、SQL 业务行或支付配置。

## 说明与补丁入口

- `flamingo/languages/readme.txt`
- `flamingo/license.txt`
- `flamingo/readme.txt`

## 异常与限制

归档展开与文件读取未报告异常。静态规则不解析动态生成的名称，不执行运行时分支，也不判断许可证或支付商户配置是否可用。

## 迁入判定

以 go_wp 现有消费者和实际调用链为准。电商、流量与构建器的人工语义分析分别见同目录专项报告；本文件只证明资料已被展开、校验并静态扫描。
