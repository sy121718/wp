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

SELECT pg_catalog.setval('public.sys_i18n_id_seq', 16042, true);
