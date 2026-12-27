-- table: ai_pending_action（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase pre
CREATE SEQUENCE public.ai_pending_action_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- @phase ddl
CREATE TABLE public.ai_pending_action (
    id bigint NOT NULL,
    action_uid character varying(36) DEFAULT ''::character varying NOT NULL,
    session_id bigint DEFAULT 0 NOT NULL,
    task_id uuid,
    operation_id uuid,
    step_uid character varying(64) DEFAULT ''::character varying NOT NULL,
    user_id bigint DEFAULT 0 NOT NULL,
    project_id character varying(64) DEFAULT ''::character varying NOT NULL,
    site_id character varying(64) DEFAULT ''::character varying NOT NULL,
    candidate_version integer DEFAULT 0 NOT NULL,
    expected_target_version bigint DEFAULT 0 NOT NULL,
    target_objects_json jsonb DEFAULT '[]'::jsonb NOT NULL,
    method character varying(12) DEFAULT ''::character varying NOT NULL,
    path text DEFAULT ''::text NOT NULL,
    query_json jsonb DEFAULT '{}'::jsonb NOT NULL,
    body_json jsonb DEFAULT '{}'::jsonb NOT NULL,
    dry_run_summary jsonb,
    idempotency_key character varying(64) DEFAULT ''::character varying NOT NULL,
    status character varying(16) DEFAULT 'pending'::character varying NOT NULL,
    result_json jsonb,
    expires_at timestamp with time zone,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL
);

ALTER SEQUENCE public.ai_pending_action_id_seq OWNED BY public.ai_pending_action.id;

ALTER TABLE ONLY public.ai_pending_action ALTER COLUMN id SET DEFAULT nextval('public.ai_pending_action_id_seq'::regclass);

CREATE UNIQUE INDEX uq_ai_pending_action_uid ON public.ai_pending_action USING btree (action_uid);

CREATE INDEX idx_ai_pending_action_session ON public.ai_pending_action USING btree (session_id, id DESC);

-- @phase constr
ALTER TABLE ONLY public.ai_pending_action
    ADD CONSTRAINT ai_pending_action_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_ai_pending_operation ON public.ai_pending_action USING btree (operation_id, id DESC) WHERE operation_id IS NOT NULL;

-- @phase comment
COMMENT ON TABLE public.ai_pending_action IS 'AI 助手写操作待确认表：运行时拦截写请求落盘，人工确认后带同一 Idempotency-Key 提交 Open API v1';

COMMENT ON COLUMN public.ai_pending_action.action_uid IS '公开唯一 ID（UUID），confirm/cancel 的路径参数';

COMMENT ON COLUMN public.ai_pending_action.session_id IS '关联 ai_session.id';

COMMENT ON COLUMN public.ai_pending_action.user_id IS '发起人：confirm 必须校验当前登录用户 == 本列';

COMMENT ON COLUMN public.ai_pending_action.method IS 'HTTP 方法（POST/PATCH/PUT/DELETE）';

COMMENT ON COLUMN public.ai_pending_action.path IS '目标 Open API v1 路径（含路径参数实值）';

COMMENT ON COLUMN public.ai_pending_action.query_json IS '目标请求的查询串（dryRun 等）';

COMMENT ON COLUMN public.ai_pending_action.body_json IS '待提交的原始 JSON 请求体';

COMMENT ON COLUMN public.ai_pending_action.dry_run_summary IS 'dryRun=true 预演摘要（Summary / Warnings / DiffPreview / PreviewURL 等）';

COMMENT ON COLUMN public.ai_pending_action.idempotency_key IS '系统级幂等键：确认执行时作为 Idempotency-Key 头传给 Open API v1';

COMMENT ON COLUMN public.ai_pending_action.status IS 'pending / executing / executed / cancelled / expired / failed';

COMMENT ON COLUMN public.ai_pending_action.result_json IS '执行结果摘要（状态码与响应体摘要）';

COMMENT ON COLUMN public.ai_pending_action.expires_at IS '过期时刻（签发起 15 分钟内有效）';
