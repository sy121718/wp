-- table: ai_task_decision（AI 任务确认决定、回执与未知结果核对台账）

-- @phase ddl
CREATE TABLE public.ai_task_decision (
    id uuid NOT NULL,
    decision_uid character varying(64) NOT NULL,
    task_id uuid NOT NULL,
    action_uid character varying(64) DEFAULT ''::character varying NOT NULL,
    candidate_version integer DEFAULT 0 NOT NULL,
    expected_target_version bigint DEFAULT 0 NOT NULL,
    actor_id bigint DEFAULT 0 NOT NULL,
    project_id character varying(64) DEFAULT ''::character varying NOT NULL,
    site_id character varying(64) DEFAULT ''::character varying NOT NULL,
    normalized_params jsonb DEFAULT '{}'::jsonb NOT NULL,
    target_objects jsonb DEFAULT '[]'::jsonb NOT NULL,
    status character varying(32) DEFAULT 'pending'::character varying NOT NULL,
    receipt_json jsonb,
    verify_json jsonb,
    reconcile_json jsonb,
    expires_at timestamp with time zone,
    decided_at timestamp with time zone,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL
);

-- @phase constr
ALTER TABLE ONLY public.ai_task_decision
    ADD CONSTRAINT ai_task_decision_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.ai_task_decision
    ADD CONSTRAINT uq_ai_task_decision_uid UNIQUE (decision_uid);

-- @phase idx
CREATE INDEX idx_ai_task_decision_task ON public.ai_task_decision USING btree (task_id, create_time DESC);
CREATE INDEX idx_ai_task_decision_action ON public.ai_task_decision USING btree (action_uid);

-- @phase fk
ALTER TABLE ONLY public.ai_task_decision
    ADD CONSTRAINT fk_ai_task_decision_task FOREIGN KEY (task_id) REFERENCES public.ai_task(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.ai_task_decision IS 'AI 任务决定与证据台账：绑定人、任务、版本、对象集、回执与未知结果核对记录';
