-- @phase ddl
CREATE TABLE public.subscription_contracts (id uuid PRIMARY KEY,project_id uuid NOT NULL,site_id uuid NOT NULL,plan_id uuid NOT NULL,source_order_id bigint NOT NULL,source_item_id bigint NOT NULL,user_id bigint NOT NULL,name text NOT NULL,state text NOT NULL CHECK(state IN ('active','paused','cancelled','attention')),version integer NOT NULL DEFAULT 1,interval_unit text NOT NULL,interval_count integer NOT NULL,anchor_day integer NOT NULL CHECK(anchor_day BETWEEN 1 AND 31),currency text NOT NULL,maximum_total bigint NOT NULL CHECK(maximum_total>=0),order_request jsonb NOT NULL,consented_at timestamptz NOT NULL,next_at timestamptz NOT NULL,period_number integer NOT NULL DEFAULT 0,open_order_id bigint,failure_code text NOT NULL DEFAULT '',attempts integer NOT NULL DEFAULT 0,create_time timestamptz NOT NULL DEFAULT now(),update_time timestamptz NOT NULL DEFAULT now(),UNIQUE(project_id,user_id,plan_id,source_item_id));
ALTER TABLE public.subscription_contracts ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.subscription_contracts FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.subscription_contracts USING (project_id = nullif(current_setting('app.project_id',true),'')::uuid) WITH CHECK (project_id = nullif(current_setting('app.project_id',true),'')::uuid);
-- @phase idx
CREATE INDEX idx_subscription_contracts_due ON public.subscription_contracts(project_id,state,next_at);

-- @phase fk
ALTER TABLE public.subscription_contracts ADD FOREIGN KEY (project_id) REFERENCES public.projects(id);
ALTER TABLE public.subscription_contracts ADD FOREIGN KEY (site_id) REFERENCES public.sites(id);
ALTER TABLE public.subscription_contracts ADD FOREIGN KEY (plan_id) REFERENCES public.subscription_plans(id);
ALTER TABLE public.subscription_contracts ADD FOREIGN KEY (source_order_id) REFERENCES public.orders(id);
ALTER TABLE public.subscription_contracts ADD FOREIGN KEY (source_item_id) REFERENCES public.order_items(id);
ALTER TABLE public.subscription_contracts ADD FOREIGN KEY (user_id) REFERENCES public.users(id);
ALTER TABLE public.subscription_contracts ADD FOREIGN KEY (open_order_id) REFERENCES public.orders(id);
