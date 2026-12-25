-- table: ai_schedule
-- @phase ddl
CREATE TABLE public.ai_schedule (
    id uuid NOT NULL,
    owner_id bigint NOT NULL CHECK (owner_id > 0),
    project_id varchar(64) NOT NULL,
    site_id varchar(64) NOT NULL,
    goal varchar(2000) NOT NULL,
    provider_key varchar(50) NOT NULL,
    model_id varchar(120) NOT NULL,
    next_run timestamptz NOT NULL,
    enabled boolean NOT NULL DEFAULT true,
    last_state varchar(32) NOT NULL DEFAULT 'scheduled',
    last_task uuid
);
-- @phase constr
ALTER TABLE ONLY public.ai_schedule ADD CONSTRAINT ai_schedule_pkey PRIMARY KEY (id);
-- @phase idx
CREATE INDEX idx_ai_schedule_due ON public.ai_schedule (next_run) WHERE enabled;
CREATE INDEX idx_ai_schedule_owner ON public.ai_schedule (owner_id, project_id, site_id);
-- @phase comment
COMMENT ON TABLE public.ai_schedule IS '工作台每日只读计划，按 UTC 存储下一次执行时刻';
