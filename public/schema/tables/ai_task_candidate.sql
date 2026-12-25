-- table: ai_task_candidate（AI 任务候选产物与版本链）

-- @phase ddl
CREATE TABLE public.ai_task_candidate (
    id uuid NOT NULL,
    candidate_uid character varying(64) NOT NULL,
    task_id uuid NOT NULL,
    target_type character varying(32) DEFAULT 'page'::character varying NOT NULL,
    target_id character varying(128) DEFAULT ''::character varying NOT NULL,
    base_version bigint DEFAULT 0 NOT NULL,
    local_edit_seq bigint DEFAULT 0 NOT NULL,
    candidate_version integer DEFAULT 1 NOT NULL,
    document_json jsonb DEFAULT '{}'::jsonb NOT NULL,
    diff_json jsonb DEFAULT '{}'::jsonb NOT NULL,
    sources_json jsonb DEFAULT '[]'::jsonb NOT NULL,
    review_status character varying(32) DEFAULT 'unchecked'::character varying NOT NULL,
    review_json jsonb,
    scope_json jsonb DEFAULT '{}'::jsonb NOT NULL,
    status character varying(32) DEFAULT 'active'::character varying NOT NULL,
    expires_at timestamp with time zone,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL
);

-- @phase constr
ALTER TABLE ONLY public.ai_task_candidate
    ADD CONSTRAINT ai_task_candidate_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.ai_task_candidate
    ADD CONSTRAINT uq_ai_task_candidate_uid UNIQUE (candidate_uid);

-- @phase idx
CREATE INDEX idx_ai_task_candidate_task ON public.ai_task_candidate USING btree (task_id, candidate_version DESC);

-- @phase fk
ALTER TABLE ONLY public.ai_task_candidate
    ADD CONSTRAINT fk_ai_task_candidate_task FOREIGN KEY (task_id) REFERENCES public.ai_task(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.ai_task_candidate IS 'AI 任务候选产物：保存基础版本、本地编辑序号、差异、来源版本与独立审核结论';
