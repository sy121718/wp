-- table: ai_task（AI 工作台统一持久任务主表：单一状态权威）

-- @phase ddl
CREATE TABLE public.ai_task (
    id uuid NOT NULL,
    session_id bigint DEFAULT 0 NOT NULL,
    owner_id bigint DEFAULT 0 NOT NULL,
    project_id character varying(64) DEFAULT ''::character varying NOT NULL,
    site_id character varying(64) DEFAULT ''::character varying NOT NULL,
    lang character varying(16) DEFAULT 'zh-CN'::character varying NOT NULL,
    source_entry character varying(64) DEFAULT 'workbench'::character varying NOT NULL,
    source_context jsonb DEFAULT '{}'::jsonb NOT NULL,
    goal text DEFAULT ''::text NOT NULL,
    forbidden jsonb DEFAULT '[]'::jsonb NOT NULL,
    acceptance jsonb DEFAULT '[]'::jsonb NOT NULL,
    plan_version integer DEFAULT 1 NOT NULL,
    plan_json jsonb DEFAULT '{}'::jsonb NOT NULL,
    status character varying(32) DEFAULT 'queued'::character varying NOT NULL,
    stop_reason text DEFAULT ''::text NOT NULL,
    budget_config jsonb DEFAULT '{}'::jsonb NOT NULL,
    usage_json jsonb DEFAULT '{}'::jsonb NOT NULL,
    active_run_id character varying(64) DEFAULT ''::character varying NOT NULL,
    next_seq bigint DEFAULT 1 NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL
);

-- @phase constr
ALTER TABLE ONLY public.ai_task
    ADD CONSTRAINT ai_task_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.ai_task
    ADD CONSTRAINT ck_ai_task_status CHECK (status = ANY (ARRAY[
        'queued'::character varying,
        'running'::character varying,
        'waiting_input'::character varying,
        'waiting_confirm'::character varying,
        'paused'::character varying,
        'reconciling'::character varying,
        'completed'::character varying,
        'partial_completed'::character varying,
        'failed'::character varying,
        'cancelled'::character varying,
        'timed_out'::character varying
    ]));

-- @phase idx
CREATE INDEX idx_ai_task_owner_status ON public.ai_task USING btree (owner_id, status, update_time DESC);
CREATE INDEX idx_ai_task_scope ON public.ai_task USING btree (project_id, site_id, update_time DESC);
CREATE INDEX idx_ai_task_session ON public.ai_task USING btree (session_id, update_time DESC);

-- @phase comment
COMMENT ON TABLE public.ai_task IS 'AI 工作台统一持久任务主表（单一状态权威，跨首页/抽屉/画布共享同一任务 ID）';
