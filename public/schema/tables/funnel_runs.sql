-- @phase ddl
CREATE TABLE public.funnel_runs (id uuid PRIMARY KEY,project_id uuid NOT NULL,site_id uuid NOT NULL,campaign_id uuid NOT NULL,version_id uuid NOT NULL,user_id bigint NOT NULL,currency text NOT NULL,state text NOT NULL CHECK(state IN ('quoted','pending','converted','declined','post_quoted','post_pending','post_converted')),bump_accepted boolean NOT NULL DEFAULT false,order_id bigint,order_no text NOT NULL DEFAULT '',post_order_id bigint,post_order_no text NOT NULL DEFAULT '',payment_instructions text NOT NULL DEFAULT '',post_payment_instructions text,order_request jsonb NOT NULL,checkout_quote text NOT NULL,post_request jsonb,post_quote text,expires_at timestamptz NOT NULL,post_expires_at timestamptz,create_time timestamptz NOT NULL DEFAULT now(),update_time timestamptz NOT NULL DEFAULT now(),main_paid boolean NOT NULL DEFAULT false,main_refunded boolean NOT NULL DEFAULT false,post_paid boolean NOT NULL DEFAULT false,post_refunded boolean NOT NULL DEFAULT false,main_net bigint NOT NULL DEFAULT 0,post_net bigint NOT NULL DEFAULT 0,facts_at timestamptz,UNIQUE(order_id),UNIQUE(post_order_id));
ALTER TABLE public.funnel_runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.funnel_runs FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.funnel_runs USING (project_id = nullif(current_setting('app.project_id',true),'')::uuid) WITH CHECK (project_id = nullif(current_setting('app.project_id',true),'')::uuid);
-- @phase idx
CREATE INDEX idx_funnel_runs_reconcile ON public.funnel_runs(project_id,state,update_time);
-- @phase fk
ALTER TABLE public.funnel_runs ADD FOREIGN KEY(project_id) REFERENCES public.projects(id);
ALTER TABLE public.funnel_runs ADD FOREIGN KEY(site_id) REFERENCES public.sites(id);
ALTER TABLE public.funnel_runs ADD FOREIGN KEY(campaign_id) REFERENCES public.funnel_campaigns(id);
ALTER TABLE public.funnel_runs ADD FOREIGN KEY(version_id) REFERENCES public.funnel_versions(id);
ALTER TABLE public.funnel_runs ADD FOREIGN KEY(order_id) REFERENCES public.orders(id);
ALTER TABLE public.funnel_runs ADD FOREIGN KEY(post_order_id) REFERENCES public.orders(id);
ALTER TABLE public.funnel_runs ADD FOREIGN KEY(user_id) REFERENCES public.users(id);
