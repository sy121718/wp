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
    frequency varchar(12) NOT NULL DEFAULT 'daily' CHECK (frequency IN ('daily', 'workdays', 'weekly', 'page_live')),
    weekday smallint NOT NULL DEFAULT 1 CHECK (weekday BETWEEN 1 AND 7),
    workflow varchar(16) NOT NULL DEFAULT '' CHECK (workflow IN ('', 'operations', 'seo', 'proactive')),
    expert_ref varchar(64) NOT NULL DEFAULT '' CHECK (expert_ref = '' OR expert_ref ~ '^expert:[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}:[1-9][0-9]{0,15}$'),
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    run_id uuid,
    started_at timestamptz,
    finished_at timestamptz,
    next_run timestamptz NOT NULL,
    event_after timestamptz NOT NULL DEFAULT now(),
    event_cursor bigint NOT NULL DEFAULT 0 CHECK (event_cursor >= 0),
    CHECK (workflow <> 'proactive' OR (project_id <> '' AND expert_ref = '' AND frequency <> 'page_live')),
    CHECK (frequency <> 'page_live' OR (project_id <> '' AND site_id <> '' AND workflow = 'seo')),
    enabled boolean NOT NULL DEFAULT true,
    last_state varchar(32) NOT NULL DEFAULT 'scheduled',
    last_task uuid
);
-- @phase constr
ALTER TABLE ONLY public.ai_schedule ADD CONSTRAINT ai_schedule_pkey PRIMARY KEY (id);
-- @phase idx
CREATE INDEX idx_ai_schedule_due ON public.ai_schedule (next_run) WHERE enabled AND run_id IS NULL;
CREATE INDEX idx_ai_schedule_owner ON public.ai_schedule (owner_id, project_id, site_id);
-- @phase comment
COMMENT ON TABLE public.ai_schedule IS '工作台只读巡检计划（北京时间），按 UTC 存储下一次执行时刻';
