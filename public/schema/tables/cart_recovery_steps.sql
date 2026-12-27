-- table: cart_recovery_steps（弃购跟进步骤）
-- @phase ddl
CREATE TABLE public.cart_recovery_steps (
 id uuid PRIMARY KEY,
 project_id uuid NOT NULL,
 site_id uuid NOT NULL,
 run_id uuid NOT NULL,
 step_key text NOT NULL,
 position integer NOT NULL CHECK(position BETWEEN 1 AND 3),
 wait_minutes integer NOT NULL CHECK(wait_minutes>=0),
 accepted_at timestamptz,
 dispatched_at timestamptz,
 template_key text NOT NULL,
 due_at timestamptz NOT NULL,
 state text NOT NULL DEFAULT 'queued' CHECK(state IN ('queued','sending','accepted','failed','unknown','suppressed','cancelled')),
 round integer NOT NULL DEFAULT 1 CHECK(round>0),
 attempt_id uuid,
 started_at timestamptz,
 dispatch_after timestamptz NOT NULL,
 failure_kind text NOT NULL DEFAULT '',
 provider_message_id text NOT NULL DEFAULT '',
 create_time timestamptz NOT NULL DEFAULT now(),
 update_time timestamptz NOT NULL DEFAULT now(),
 UNIQUE(run_id,step_key),
 UNIQUE(id,project_id,site_id)
);
ALTER TABLE public.cart_recovery_steps ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.cart_recovery_steps FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.cart_recovery_steps USING(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid) WITH CHECK(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid);
-- @phase idx
CREATE INDEX idx_cart_recovery_steps_due ON public.cart_recovery_steps(project_id,state,dispatch_after);
-- @phase fk
ALTER TABLE public.cart_recovery_steps ADD CONSTRAINT cart_recovery_steps_run_fkey FOREIGN KEY(run_id,project_id,site_id) REFERENCES public.cart_recovery_runs(id,project_id,site_id) ON DELETE CASCADE;
