-- table: cart_recovery_attempts（弃购步骤发送尝试）
-- @phase ddl
CREATE TABLE public.cart_recovery_attempts (
 id uuid PRIMARY KEY,
 project_id uuid NOT NULL,
 site_id uuid NOT NULL,
 step_id uuid NOT NULL,
 round integer NOT NULL,
 state text NOT NULL CHECK(state IN ('sending','accepted','failed','unknown','suppressed')),
 failure_kind text NOT NULL DEFAULT '',
 provider_message_id text NOT NULL DEFAULT '',
 resolution text NOT NULL DEFAULT '',
 review_note text NOT NULL DEFAULT '',
 operator_id bigint NOT NULL DEFAULT 0,
 create_time timestamptz NOT NULL DEFAULT now(),
 update_time timestamptz NOT NULL DEFAULT now(),
 UNIQUE(step_id,round)
);
ALTER TABLE public.cart_recovery_attempts ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.cart_recovery_attempts FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.cart_recovery_attempts USING(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid) WITH CHECK(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid);
-- @phase fk
ALTER TABLE public.cart_recovery_attempts ADD CONSTRAINT cart_recovery_attempts_step_fkey FOREIGN KEY(step_id,project_id,site_id) REFERENCES public.cart_recovery_steps(id,project_id,site_id) ON DELETE CASCADE;
