-- table: currency_rate_sync_logs（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase ddl
-- 汇率同步日志与待人工确认记录：追加式，禁止改删。
-- status = pending_review 表示偏离超阈值、暂未入 currency_rates，等人工确认或忽略。
CREATE TABLE public.currency_rate_sync_logs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid,
    base_code text NOT NULL,
    quote_code text NOT NULL,
    rate numeric(18,8),
    previous_rate numeric(18,8),
    deviation_pct numeric(10,2),
    source text DEFAULT 'auto'::text NOT NULL,
    sync_day date NOT NULL,
    status text DEFAULT 'ok'::text NOT NULL,
    message text DEFAULT ''::text NOT NULL,
    rate_id bigint,
    reviewed_by text DEFAULT ''::text NOT NULL,
    reviewed_at timestamp with time zone,
    resolved_log_id uuid,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT ck_fx_sync_status CHECK ((status = ANY (ARRAY['ok'::text, 'failed'::text, 'pending_review'::text, 'approved'::text, 'ignored'::text]))),
    CONSTRAINT ck_fx_sync_codes CHECK (((btrim(base_code) <> ''::text) AND (btrim(quote_code) <> ''::text)))
);

CREATE TRIGGER trg_fx_sync_logs_append_only BEFORE DELETE OR UPDATE ON public.currency_rate_sync_logs FOR EACH ROW EXECUTE FUNCTION public.master_data_changes_append_only();

-- 工程隔离：project_id 可空，NULL 表示全站同步日志，用「全局行逃生」谓词。
ALTER TABLE ONLY public.currency_rate_sync_logs FORCE ROW LEVEL SECURITY;

ALTER TABLE public.currency_rate_sync_logs ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.currency_rate_sync_logs USING (((project_id IS NULL) OR (project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))) WITH CHECK (((project_id IS NULL) OR (project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)));

-- @phase constr
ALTER TABLE ONLY public.currency_rate_sync_logs
    ADD CONSTRAINT currency_rate_sync_logs_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_fx_sync_logs_day ON public.currency_rate_sync_logs USING btree (sync_day DESC, create_time DESC);

CREATE INDEX idx_fx_sync_logs_pending ON public.currency_rate_sync_logs USING btree (project_id, create_time DESC) WHERE (status = 'pending_review'::text);

-- 一条待确认只能被处理一次：结果行用 resolved_log_id 指回原行，唯一约束天然防重。
CREATE UNIQUE INDEX uq_fx_sync_logs_resolved ON public.currency_rate_sync_logs USING btree (resolved_log_id) WHERE (resolved_log_id IS NOT NULL);

-- @phase comment
COMMENT ON TABLE public.currency_rate_sync_logs IS '汇率同步日志（追加式，禁止改删）：ok 成功 / failed 失败 / pending_review 待人工确认 / approved 已确认入表 / ignored 已忽略';

COMMENT ON COLUMN public.currency_rate_sync_logs.deviation_pct IS '相对上一条汇率的偏离百分比：仅在 pending_review 时有意义';

COMMENT ON COLUMN public.currency_rate_sync_logs.rate_id IS '确认入表后写入的 currency_rates.id；pending_review / failed 时为空';

COMMENT ON COLUMN public.currency_rate_sync_logs.reviewed_by IS '人工确认 / 忽略的操作人；未处理为空串';

COMMENT ON COLUMN public.currency_rate_sync_logs.resolved_log_id IS '结果行指回它处理的 pending_review 原行；部分唯一索引保证一条待确认只能被处理一次';
