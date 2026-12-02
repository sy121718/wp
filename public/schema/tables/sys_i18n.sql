-- table: sys_i18n（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase pre
CREATE SEQUENCE public.sys_i18n_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- @phase ddl
CREATE TABLE public.sys_i18n (
    id bigint NOT NULL,
    item_key character varying(100) NOT NULL,
    lang character varying(10) NOT NULL,
    item_value text NOT NULL,
    http_code integer DEFAULT 0,
    status smallint DEFAULT 1 NOT NULL,
    create_time timestamp with time zone,
    update_time timestamp with time zone,
    category character varying(20),
    remark character varying(200)
);

ALTER SEQUENCE public.sys_i18n_id_seq OWNED BY public.sys_i18n.id;

ALTER TABLE ONLY public.sys_i18n ALTER COLUMN id SET DEFAULT nextval('public.sys_i18n_id_seq'::regclass);

-- @phase constr
ALTER TABLE ONLY public.sys_i18n
    ADD CONSTRAINT sys_i18n_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.sys_i18n
    ADD CONSTRAINT uk_sys_i18n_key_lang UNIQUE (item_key, lang);

-- @phase idx
CREATE INDEX idx_sys_i18n_category ON public.sys_i18n USING btree (category);

CREATE INDEX idx_sys_i18n_status ON public.sys_i18n USING btree (status);

-- @phase comment
COMMENT ON TABLE public.sys_i18n IS 'i18n 国际化配置表';

COMMENT ON COLUMN public.sys_i18n.item_key IS '文案键';

COMMENT ON COLUMN public.sys_i18n.lang IS '语言代码';

COMMENT ON COLUMN public.sys_i18n.item_value IS '文案值';

COMMENT ON COLUMN public.sys_i18n.http_code IS 'HTTP 状态码';

COMMENT ON COLUMN public.sys_i18n.status IS '状态：0禁用 1启用';

COMMENT ON COLUMN public.sys_i18n.create_time IS '审计 DB-018：由 timestamp 统一为 timestamptz；历史值按会话时区解释';

COMMENT ON COLUMN public.sys_i18n.update_time IS '审计 DB-018：由 timestamp 统一为 timestamptz；历史值按会话时区解释';

COMMENT ON COLUMN public.sys_i18n.category IS '分类：error/ui/msg';

COMMENT ON COLUMN public.sys_i18n.remark IS '备注说明（词条来源文件等）';

-- @phase data

INSERT INTO public.sys_i18n (id, item_key, lang, item_value, http_code, status, create_time, update_time, category, remark) VALUES
	(15961, 'ErrCorrReason', 'zh-CN', '更正必须填写原因', 422, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'correction', 'internal/module/correction/enums'),
	(15962, 'ErrCorrReason', 'en-US', 'A reason is required for a correction', 422, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'correction', 'internal/module/correction/enums'),
	(15963, 'ErrCorrField', 'zh-CN', '该字段不允许更正，或没有实际改动', 422, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'correction', 'internal/module/correction/enums'),
	(15964, 'ErrCorrField', 'en-US', 'This field is not editable via correction, or nothing changed', 422, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'correction', 'internal/module/correction/enums'),
	(15965, 'ErrCorrFrozen', 'zh-CN', '只有已冻结的单据才需要走更正', 409, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'correction', 'internal/module/correction/enums'),
	(15966, 'ErrCorrFrozen', 'en-US', 'Only frozen documents are corrected this way', 409, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'correction', 'internal/module/correction/enums'),
	(15967, 'ErrCorrNone', 'zh-CN', '更正记录不存在', 404, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'correction', 'internal/module/correction/enums'),
	(15968, 'ErrCorrNone', 'en-US', 'The correction record does not exist', 404, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'correction', 'internal/module/correction/enums'),
	(15969, 'ErrCorrVersion', 'zh-CN', '更正版本冲突，请刷新后重试', 409, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'correction', 'internal/module/correction/enums'),
	(15970, 'ErrCorrVersion', 'en-US', 'Correction version conflict; refresh and retry', 409, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'correction', 'internal/module/correction/enums'),
	(15971, 'ErrCorrDoc', 'zh-CN', '单据类型未注册或不存在', 404, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'correction', 'internal/module/correction/enums'),
	(15972, 'ErrCorrDoc', 'en-US', 'Document type is not registered or the document is missing', 404, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'correction', 'internal/module/correction/enums'),
	(15973, 'ErrCorrAttach', 'zh-CN', '更正凭证不存在', 422, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'correction', 'internal/module/correction/enums'),
	(15974, 'ErrCorrAttach', 'en-US', 'The correction attachment does not exist', 422, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'correction', 'internal/module/correction/enums'),
	(15975, 'corrHist', 'zh-CN', '更正历史', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'correction', 'internal/templates/admin/partials/correction_history.html'),
	(15976, 'corrHist', 'en-US', 'Correction history', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'correction', 'internal/templates/admin/partials/correction_history.html'),
	(15977, 'corrNoHist', 'zh-CN', '这张单据还没有更正记录', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'correction', 'internal/templates/admin/partials/correction_history.html'),
	(15978, 'corrNoHist', 'en-US', 'No corrections recorded for this document yet', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'correction', 'internal/templates/admin/partials/correction_history.html'),
	(15979, 'corrReason', 'zh-CN', '原因', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'correction', 'internal/templates/admin/partials/correction_drawer.html'),
	(15980, 'corrReason', 'en-US', 'Reason', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'correction', 'internal/templates/admin/partials/correction_drawer.html'),
	(15981, 'corrHint', 'zh-CN', '更正会记录修改前后的完整快照与原因，历史不可删除；不会解冻或撤回单据。', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'correction', 'internal/templates/admin/partials/correction_drawer.html'),
	(15982, 'corrHint', 'en-US', 'A correction records full before/after snapshots and a reason and cannot be deleted; it does not unfreeze or undo the document.', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'correction', 'internal/templates/admin/partials/correction_drawer.html'),
	(15983, 'corrSubmit', 'zh-CN', '提交更正', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'correction', 'internal/templates/admin/partials/correction_drawer.html'),
	(15984, 'corrSubmit', 'en-US', 'Submit correction', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'correction', 'internal/templates/admin/partials/correction_drawer.html')
ON CONFLICT DO NOTHING;


INSERT INTO public.sys_i18n (id, item_key, lang, item_value, http_code, status, create_time, update_time, category, remark) VALUES
	(16249, 'ovWhTitle', 'zh-CN', '仓库概览', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16250, 'ovWhTitle', 'en-US', 'Warehouse overview', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16251, 'ovWhSub', 'zh-CN', '库存货值、各仓出库对比、SKU 出库排行与实时预警。', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16252, 'ovWhSub', 'en-US', 'Stock value, per-warehouse outbound comparison, SKU outbound ranking and live alerts.', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16253, 'ovWhCount', 'zh-CN', '启用仓', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16254, 'ovWhCount', 'en-US', 'Active warehouses', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16255, 'ovStockValue', 'zh-CN', '库存总货值', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16256, 'ovStockValue', 'en-US', 'Total stock value', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16257, 'ovOnHand', 'zh-CN', '总在库 / 可售', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16258, 'ovOnHand', 'en-US', 'On hand / available', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16259, 'ovPeriodOut', 'zh-CN', '周期出库件数', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16260, 'ovPeriodOut', 'en-US', 'Outbound units in period', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16261, 'ovAlerts', 'zh-CN', '实时预警', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16262, 'ovAlerts', 'en-US', 'Live alerts', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16263, 'ovAlertOut', 'zh-CN', '缺货', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16264, 'ovAlertOut', 'en-US', 'Out of stock', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16265, 'ovAlertLow', 'zh-CN', '低库存', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16266, 'ovAlertLow', 'en-US', 'Low stock', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16267, 'ovAlertOver', 'zh-CN', '积压', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16268, 'ovAlertOver', 'en-US', 'Overstock', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16269, 'ovGoAlerts', 'zh-CN', '查看预警清单', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16270, 'ovGoAlerts', 'en-US', 'View alert list', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16271, 'ovWhOutCmp', 'zh-CN', '各仓出库对比', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16272, 'ovWhOutCmp', 'en-US', 'Per-warehouse outbound', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16273, 'ovColWarehouse', 'zh-CN', '仓库', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16274, 'ovColWarehouse', 'en-US', 'Warehouse', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16275, 'ovColSkuCount', 'zh-CN', 'SKU 数', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16276, 'ovColSkuCount', 'en-US', 'SKU count', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16277, 'ovColOnHand', 'zh-CN', '在库', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16278, 'ovColOnHand', 'en-US', 'On hand', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16279, 'ovColAvail', 'zh-CN', '可售', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16280, 'ovColAvail', 'en-US', 'Available', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16281, 'ovColValue', 'zh-CN', '货值', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16282, 'ovColValue', 'en-US', 'Stock value', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16283, 'ovColPeriodOut', 'zh-CN', '周期出库', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16284, 'ovColPeriodOut', 'en-US', 'Outbound', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16285, 'ovColShare', 'zh-CN', '占比', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16286, 'ovColShare', 'en-US', 'Share', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16287, 'ovNoWarehouses', 'zh-CN', '还没有启用的仓库', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16288, 'ovNoWarehouses', 'en-US', 'No active warehouses yet', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16289, 'ovTopSku', 'zh-CN', '出库排行 Top 20', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16290, 'ovTopSku', 'en-US', 'Top 20 outbound SKUs', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16291, 'ovColSku', 'zh-CN', 'SKU', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16292, 'ovColSku', 'en-US', 'SKU', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16293, 'ovColName', 'zh-CN', '名称', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16294, 'ovColName', 'en-US', 'Name', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16295, 'ovColDaily', 'zh-CN', '日均', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16296, 'ovColDaily', 'en-US', 'Daily avg', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16297, 'ovColDos', 'zh-CN', '预计可售天数', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16298, 'ovColDos', 'en-US', 'Days of stock', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16299, 'ovNoOut', 'zh-CN', '本周期还没有出库记录', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16300, 'ovNoOut', 'en-US', 'No outbound records this period', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16301, 'skuCatTitle', 'zh-CN', 'SKU 目录', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16302, 'skuCatTitle', 'en-US', 'SKU catalog', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16303, 'skuCatSub', 'zh-CN', 'SKU 主档：名称 / 规格 / 条码 / 预警覆盖；库存与成本在「仓库库存」。', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16304, 'skuCatSub', 'en-US', 'SKU master data: name / spec / barcode / alert overrides; stock and cost live under warehouse stock.', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16305, 'skuCatList', 'zh-CN', 'SKU 主档', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16306, 'skuCatList', 'en-US', 'SKU master data', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16307, 'skuCatNew', 'zh-CN', '新建 SKU', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16308, 'skuCatNew', 'en-US', 'New SKU', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16309, 'skuCatEmpty', 'zh-CN', '还没有 SKU 主档', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16310, 'skuCatEmpty', 'en-US', 'No SKU master data yet', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16311, 'skuColCode', 'zh-CN', 'SKU 编码', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16312, 'skuColCode', 'en-US', 'SKU code', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16313, 'skuColName', 'zh-CN', '名称', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16314, 'skuColName', 'en-US', 'Name', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16315, 'skuColSpec', 'zh-CN', '规格', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16316, 'skuColSpec', 'en-US', 'Spec', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16317, 'skuColBarcode', 'zh-CN', '条码', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16318, 'skuColBarcode', 'en-US', 'Barcode', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16319, 'skuColStatus', 'zh-CN', '状态', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16320, 'skuColStatus', 'en-US', 'Status', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16321, 'skuColUnit', 'zh-CN', '单位', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16322, 'skuColUnit', 'en-US', 'Unit', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16323, 'skuStatusOn', 'zh-CN', '启用', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16324, 'skuStatusOn', 'en-US', 'Active', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16325, 'skuStatusOff', 'zh-CN', '停用', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16326, 'skuStatusOff', 'en-US', 'Disabled', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16327, 'skuAlertFixed', 'zh-CN', '预警固定阈值', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16328, 'skuAlertFixed', 'en-US', 'Alert fixed threshold', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16329, 'skuAlertOff', 'zh-CN', '该 SKU 不参与预警', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16330, 'skuAlertOff', 'en-US', 'Exclude this SKU from alerts', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16331, 'alertsTitle', 'zh-CN', '库存预警', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16332, 'alertsTitle', 'en-US', 'Stock alerts', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16333, 'alertsSub', 'zh-CN', '实时计算：缺货 / 低库存 / 积压；优先级 SKU 固定阈值 > 动态补货点。', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16334, 'alertsSub', 'en-US', 'Computed live: out of stock / low / overstock; priority SKU fixed threshold > dynamic reorder point.', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16335, 'alertsOut', 'zh-CN', '缺货', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16336, 'alertsOut', 'en-US', 'Out of stock', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16337, 'alertsLow', 'zh-CN', '低库存', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16338, 'alertsLow', 'en-US', 'Low stock', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16339, 'alertsOver', 'zh-CN', '积压', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16340, 'alertsOver', 'en-US', 'Overstock', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16341, 'alertsOutEmpty', 'zh-CN', '没有缺货 SKU', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16342, 'alertsOutEmpty', 'en-US', 'No out-of-stock SKUs', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16343, 'alertsLowEmpty', 'zh-CN', '没有低库存 SKU', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16344, 'alertsLowEmpty', 'en-US', 'No low-stock SKUs', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16345, 'alertsOverEmpty', 'zh-CN', '没有积压 SKU', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16346, 'alertsOverEmpty', 'en-US', 'No overstock SKUs', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16347, 'alertInTransit', 'zh-CN', '在途', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16348, 'alertInTransit', 'en-US', 'In transit', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16349, 'alertColSuggest', 'zh-CN', '建议补货', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16350, 'alertColSuggest', 'en-US', 'Suggested reorder', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16351, 'invSetTitle', 'zh-CN', '仓库设置', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16352, 'invSetTitle', 'en-US', 'Warehouse settings', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16353, 'invSetSub', 'zh-CN', '动态预警参数与凭证要求；保存即生效并写设置审计。', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16354, 'invSetSub', 'en-US', 'Dynamic alert parameters and voucher requirements; saved changes take effect and are audited.', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16355, 'invSetAlert', 'zh-CN', '动态预警', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16356, 'invSetAlert', 'en-US', 'Dynamic alerts', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16357, 'invSetAlertOn', 'zh-CN', '启用库存预警', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16358, 'invSetAlertOn', 'en-US', 'Enable stock alerts', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16359, 'invSetLead', 'zh-CN', '默认提前期（天）', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16360, 'invSetLead', 'en-US', 'Default lead days', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16361, 'invSetSafety', 'zh-CN', '默认安全天数', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16362, 'invSetSafety', 'en-US', 'Default safety days', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16363, 'invSetCycle', 'zh-CN', '补货周期（天）', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16364, 'invSetCycle', 'en-US', 'Replenish cycle (days)', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16365, 'invSetOver', 'zh-CN', '积压判定天数', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16366, 'invSetOver', 'en-US', 'Overstock window (days)', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16367, 'invSetVoucher', 'zh-CN', '凭证要求', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16368, 'invSetVoucher', 'en-US', 'Voucher requirements', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16369, 'invSetShipV', 'zh-CN', '出库必须上传凭证', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16370, 'invSetShipV', 'en-US', 'Require voucher for outbound', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16371, 'invSetTrV', 'zh-CN', '调拨必须上传凭证', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16372, 'invSetTrV', 'en-US', 'Require voucher for transfer', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16373, 'invSetRetV', 'zh-CN', '退货入库必须上传凭证', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16374, 'invSetRetV', 'en-US', 'Require voucher for return inbound', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16375, 'invSetRevalV', 'zh-CN', '成本重估必须上传凭证', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages'),
	(16376, 'invSetRevalV', 'en-US', 'Require voucher for cost revaluation', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b pages')
ON CONFLICT DO NOTHING;


INSERT INTO public.sys_i18n (id, item_key, lang, item_value, http_code, status, create_time, update_time, category, remark) VALUES
	(16377, 'skuNameHint', 'zh-CN', '名称 / 条码 / 图片归 SKU 主档，请到「SKU 目录」修改。', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b rework'),
	(16378, 'skuNameHint', 'en-US', 'Name / barcode / image live in SKU master data; edit them under SKU catalog.', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b rework'),
	(16379, 'revalTitle', 'zh-CN', '成本重估', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b rework'),
	(16380, 'revalTitle', 'en-US', 'Cost revaluation', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b rework'),
	(16381, 'revalHint', 'zh-CN', '重估只改该仓该 SKU 的主币种移动加权平均成本，影响后续出库；历史流水与已冻结单据不变。', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b rework'),
	(16382, 'revalHint', 'en-US', 'Revaluation changes only this warehouse SKU''s base-currency weighted-average cost for future outbound; history and frozen documents are untouched.', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b rework'),
	(16383, 'revalCost', 'zh-CN', '新成本（主币种）', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b rework'),
	(16384, 'revalCost', 'en-US', 'New cost (base currency)', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b rework'),
	(16385, 'revalVoucher', 'zh-CN', '凭证', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b rework'),
	(16386, 'revalVoucher', 'en-US', 'Voucher', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b rework'),
	(16387, 'revalPick', 'zh-CN', '从媒体库选凭证', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b rework'),
	(16388, 'revalPick', 'en-US', 'Pick a voucher from the media library', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b rework'),
	(16389, 'revalSubmit', 'zh-CN', '提交重估', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b rework'),
	(16390, 'revalSubmit', 'en-US', 'Submit revaluation', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b rework'),
	(16391, 'whSellable', 'zh-CN', '参与销售（可售与预占只计入参与销售的仓）', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b rework'),
	(16392, 'whSellable', 'en-US', 'Participates in sales (only sellable warehouses count toward availability and reservations)', 200, 1, '2026-12-02 00:00:00+00', '2026-12-02 00:00:00+00', 'inventory', 'stage-b rework')
ON CONFLICT DO NOTHING;

SELECT pg_catalog.setval('public.sys_i18n_id_seq', 16392, true);
