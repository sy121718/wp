-- @phase ddl
CREATE TABLE public.subscription_periods (id uuid PRIMARY KEY,project_id uuid NOT NULL,contract_id uuid NOT NULL,period_number integer NOT NULL,due_at timestamptz NOT NULL,order_id bigint NOT NULL,order_no text NOT NULL,total bigint NOT NULL,currency text NOT NULL,payment_instructions text NOT NULL DEFAULT '',state text NOT NULL CHECK(state IN ('pending','paid','cancelled')),create_time timestamptz NOT NULL DEFAULT now(),update_time timestamptz NOT NULL DEFAULT now(),UNIQUE(contract_id,period_number),UNIQUE(order_id));
ALTER TABLE public.subscription_periods ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.subscription_periods FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.subscription_periods USING (project_id = nullif(current_setting('app.project_id',true),'')::uuid) WITH CHECK (project_id = nullif(current_setting('app.project_id',true),'')::uuid);
-- @phase idx

-- @phase fk
ALTER TABLE public.subscription_periods ADD FOREIGN KEY (project_id) REFERENCES public.projects(id);
ALTER TABLE public.subscription_periods ADD FOREIGN KEY (contract_id) REFERENCES public.subscription_contracts(id);
ALTER TABLE public.subscription_periods ADD FOREIGN KEY (order_id) REFERENCES public.orders(id);
