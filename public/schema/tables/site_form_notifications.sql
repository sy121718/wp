-- table: site_form_notifications（站点表单通知意图）
-- @phase ddl
CREATE TABLE public.site_form_notifications (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL,
    site_id uuid NOT NULL,
    submission_id bigint NOT NULL UNIQUE,
    state text NOT NULL DEFAULT 'queued' CHECK (state IN ('queued','sending','accepted','failed','blocked','unknown','suppressed')),
    round integer NOT NULL DEFAULT 1 CHECK (round > 0),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    round_attempts integer NOT NULL DEFAULT 0 CHECK (round_attempts >= 0),
    attempt_id uuid,
    recipient text NOT NULL DEFAULT '',
    failure_kind text NOT NULL DEFAULT '',
    provider_message_id text NOT NULL DEFAULT '',
    started_at timestamptz,
    dispatch_after timestamptz NOT NULL DEFAULT now(),
    dispatched_at timestamptz,
    update_time timestamptz NOT NULL DEFAULT now(),
    create_time timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, project_id, site_id)
);
ALTER TABLE public.site_form_notifications ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.site_form_notifications FORCE ROW LEVEL SECURITY;
CREATE POLICY p_site_form_notifications_project ON public.site_form_notifications USING (project_id = NULLIF(current_setting('app.project_id', true), '')::uuid) WITH CHECK (project_id = NULLIF(current_setting('app.project_id', true), '')::uuid);
-- @phase idx
CREATE INDEX idx_site_form_notifications_state ON public.site_form_notifications (project_id, state, dispatch_after, id);
-- @phase fk
ALTER TABLE public.site_form_notifications ADD CONSTRAINT site_form_notifications_submission_fkey FOREIGN KEY (submission_id, project_id, site_id) REFERENCES public.site_form_submissions(id, project_id, source_site_id) ON DELETE CASCADE;
-- @phase comment
COMMENT ON TABLE public.site_form_notifications IS '与表单收件同事务提交、由既有队列异步派发的通知意图；accepted只表示提供方接收，unknown禁止自动重发';
