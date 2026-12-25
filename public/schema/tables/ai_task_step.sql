-- table: ai_task_step（AI 任务运行步骤与租约代次表）

-- @phase ddl
CREATE TABLE public.ai_task_step (
    id uuid NOT NULL,
    task_id uuid NOT NULL,
    run_id character varying(64) DEFAULT ''::character varying NOT NULL,
    step_uid character varying(64) NOT NULL,
    plan_version integer DEFAULT 1 NOT NULL,
    deps jsonb DEFAULT '[]'::jsonb NOT NULL,
    tool_name character varying(128) DEFAULT ''::character varying NOT NULL,
    input_version character varying(64) DEFAULT ''::character varying NOT NULL,
    input_json jsonb DEFAULT '{}'::jsonb NOT NULL,
    status character varying(32) DEFAULT 'queued'::character varying NOT NULL,
    attempt integer DEFAULT 0 NOT NULL,
    lease_owner character varying(128) DEFAULT ''::character varying NOT NULL,
    lease_epoch bigint DEFAULT 0 NOT NULL,
    lease_until timestamp with time zone,
    idempotency_key character varying(128) DEFAULT ''::character varying NOT NULL,
    result_ref jsonb,
    error_kind character varying(64) DEFAULT ''::character varying NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL
);

-- @phase constr
ALTER TABLE ONLY public.ai_task_step
    ADD CONSTRAINT ai_task_step_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.ai_task_step
    ADD CONSTRAINT uq_ai_task_step_uid UNIQUE (task_id, run_id, step_uid);

-- @phase idx
CREATE INDEX idx_ai_task_step_claim ON public.ai_task_step USING btree (status, lease_until);
CREATE INDEX idx_ai_task_step_task ON public.ai_task_step USING btree (task_id, plan_version);

-- @phase fk
ALTER TABLE ONLY public.ai_task_step
    ADD CONSTRAINT fk_ai_task_step_task FOREIGN KEY (task_id) REFERENCES public.ai_task(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.ai_task_step IS 'AI 任务步骤表：支持依赖重算、租约代次防迟到回写与幂等键核对';
