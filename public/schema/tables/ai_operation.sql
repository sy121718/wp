-- table: ai_operation
-- @phase ddl
CREATE TABLE public.ai_operation (
    id uuid NOT NULL,
    owner_id bigint NOT NULL CHECK (owner_id > 0),
    project_id uuid NOT NULL,
    site_id varchar(64) NOT NULL DEFAULT '',
    metric varchar(40) NOT NULL,
    source varchar(32) NOT NULL,
    state varchar(16) NOT NULL CHECK (state IN ('suggested','open','handled','reviewed','dismissed')),
    is_current boolean NOT NULL DEFAULT true,
    version bigint NOT NULL DEFAULT 1,
    baseline jsonb NOT NULL,
    latest jsonb,
    comparison varchar(16) NOT NULL DEFAULT '' CHECK (comparison IN ('','improved','unchanged','worse','incomparable')),
    reason varchar(20) NOT NULL DEFAULT '',
    handled_by varchar(12) NOT NULL DEFAULT '' CHECK (handled_by IN ('','manual','assistant')),
    note varchar(200) NOT NULL DEFAULT '',
    lesson varchar(200) NOT NULL DEFAULT '',
    CONSTRAINT ck_ai_operation_notice CHECK (
      (notice_id IS NULL AND notice_data IS NULL AND notice_task_id IS NULL AND NOT notice_read)
      OR (notice_id IS NOT NULL AND notice_data IS NOT NULL AND jsonb_typeof(notice_data) = 'object' AND observed_at IS NOT NULL)
    ),
    handled_at timestamptz,
    checked_at timestamptz,
    create_time timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    update_time timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expert_tasks jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(expert_tasks) = 'object'),
    observed_at timestamptz,
    recovered boolean NOT NULL DEFAULT false,
    notice_id uuid,
    notice_data jsonb,
    notice_read boolean NOT NULL DEFAULT false,
    notice_task_id uuid
);
ALTER TABLE ONLY public.ai_operation FORCE ROW LEVEL SECURITY;
ALTER TABLE public.ai_operation ENABLE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.ai_operation
    USING (project_id = NULLIF(current_setting('app.project_id', true), '')::uuid)
    WITH CHECK (project_id = NULLIF(current_setting('app.project_id', true), '')::uuid);

-- @phase constr
ALTER TABLE ONLY public.ai_operation ADD CONSTRAINT ai_operation_pkey PRIMARY KEY (id);
-- @phase idx
CREATE UNIQUE INDEX uq_ai_operation_current ON public.ai_operation(owner_id,project_id,site_id,metric) WHERE is_current;
CREATE INDEX ix_ai_operation_reviewed ON public.ai_operation(owner_id,project_id,site_id) WHERE state='reviewed';
-- @phase fk
ALTER TABLE ONLY public.ai_operation ADD CONSTRAINT ai_operation_project_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;
ALTER TABLE ONLY public.ai_operation ADD CONSTRAINT ai_operation_notice_task_fkey FOREIGN KEY (notice_task_id) REFERENCES public.ai_task(id) ON DELETE SET NULL;
-- @phase comment
COMMENT ON TABLE public.ai_operation IS '同一账号、工程、站点与经营指标的建议、立项基线及处理后复查；重新立项保留旧轮次';
COMMENT ON COLUMN public.ai_operation.expert_tasks IS '本轮开放期间各专家最后一次成功拟方案的任务 ID，按角色去重，复查仅统计参与情况';
COMMENT ON COLUMN public.ai_operation.notice_data IS '最近一次主动提醒的授权指标快照及排序依据，不保存业务笔记或经验正文';
