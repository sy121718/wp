-- table: site_form_notification_attempts（站点表单通知发送尝试）
-- @phase ddl
CREATE TABLE public.site_form_notification_attempts (
    id uuid PRIMARY KEY,
    notification_id uuid NOT NULL,
    project_id uuid NOT NULL,
    site_id uuid NOT NULL,
    round integer NOT NULL,
    state text NOT NULL CHECK (state IN ('sending','accepted','failed','blocked','unknown','suppressed')),
    recipient text NOT NULL DEFAULT '',
    failure_kind text NOT NULL DEFAULT '',
    provider_message_id text NOT NULL DEFAULT '',
    resolution text NOT NULL DEFAULT '',
    review_note text NOT NULL DEFAULT '',
    operator_id text NOT NULL DEFAULT '',
    started_at timestamptz NOT NULL,
    finished_at timestamptz
);
ALTER TABLE public.site_form_notification_attempts ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.site_form_notification_attempts FORCE ROW LEVEL SECURITY;
CREATE POLICY p_site_form_notification_attempts_project ON public.site_form_notification_attempts USING (project_id = NULLIF(current_setting('app.project_id', true), '')::uuid) WITH CHECK (project_id = NULLIF(current_setting('app.project_id', true), '')::uuid);
-- @phase idx
CREATE INDEX idx_site_form_notification_attempts_notification ON public.site_form_notification_attempts (project_id, notification_id, started_at, id);
-- @phase fk
ALTER TABLE public.site_form_notification_attempts ADD CONSTRAINT site_form_notification_attempts_notification_fkey FOREIGN KEY (notification_id, project_id, site_id) REFERENCES public.site_form_notifications(id, project_id, site_id) ON DELETE CASCADE;
-- @phase comment
COMMENT ON TABLE public.site_form_notification_attempts IS '每次通知发送的独立身份、真实结果与人工核对依据；不声称SMTP恰好一次';
