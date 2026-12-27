-- table: cart_recovery_runs（弃购跟进运行）
-- @phase ddl
CREATE TABLE public.cart_recovery_runs (
 id uuid PRIMARY KEY,
 project_id uuid NOT NULL,
 site_id uuid NOT NULL,
 snapshot_id uuid NOT NULL,
 revision text NOT NULL,
 fingerprint text NOT NULL,
 source_active_at timestamptz NOT NULL,
 start_after timestamptz NOT NULL,
 source_items jsonb NOT NULL,
 source_total bigint NOT NULL,
 source_currency text NOT NULL,
 email text NOT NULL,
 automatic boolean NOT NULL DEFAULT false,
 operator_id bigint NOT NULL DEFAULT 0,
 state text NOT NULL CHECK(state IN ('active','completed','cancelled','failed','unknown','suppressed')),
 failure_kind text NOT NULL DEFAULT '',
 create_time timestamptz NOT NULL DEFAULT now(),
 update_time timestamptz NOT NULL DEFAULT now(),
 UNIQUE(snapshot_id,fingerprint),
 UNIQUE(id,project_id,site_id)
);
ALTER TABLE public.cart_recovery_runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.cart_recovery_runs FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.cart_recovery_runs USING(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid) WITH CHECK(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid);
-- @phase idx
CREATE INDEX idx_cart_recovery_runs_pending ON public.cart_recovery_runs(project_id,state,create_time);
-- @phase fk
ALTER TABLE public.cart_recovery_runs ADD CONSTRAINT cart_recovery_runs_snapshot_fkey FOREIGN KEY(snapshot_id,project_id,site_id) REFERENCES public.cart_snapshots(id,project_id,site_id) ON DELETE CASCADE;
