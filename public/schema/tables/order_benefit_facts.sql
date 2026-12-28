-- table: order_benefit_facts
-- @phase ddl
CREATE TABLE public.order_benefit_facts (
 order_id bigint PRIMARY KEY, project_id uuid NOT NULL, source_site_id uuid NOT NULL,
 consumer_mask bigint NOT NULL DEFAULT 0 CHECK(consumer_mask>=0),
 authenticated_user_id bigint NOT NULL DEFAULT 0, actor_hash text NOT NULL DEFAULT '', acquisition_id text NOT NULL DEFAULT '',
 order_no text NOT NULL DEFAULT '', status text NOT NULL DEFAULT '', currency text NOT NULL DEFAULT '',
 basis bigint NOT NULL DEFAULT 0 CHECK(basis>=0), total bigint NOT NULL DEFAULT 0 CHECK(total>=0), refunded bigint NOT NULL DEFAULT 0 CHECK(refunded>=0),
 paid_at timestamptz, revision bigint NOT NULL DEFAULT 1, loyalty_revision bigint NOT NULL DEFAULT 0, affiliate_revision bigint NOT NULL DEFAULT 0,
 create_time timestamptz NOT NULL DEFAULT now(), update_time timestamptz NOT NULL DEFAULT now(),
 UNIQUE(order_id,project_id,source_site_id)
);
ALTER TABLE public.order_benefit_facts ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.order_benefit_facts FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.order_benefit_facts USING(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid) WITH CHECK(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid);
-- @phase idx
CREATE INDEX order_benefit_facts_scan ON public.order_benefit_facts(project_id,order_id);
CREATE INDEX order_benefit_paid_user ON public.order_benefit_facts(project_id,source_site_id,authenticated_user_id,paid_at) WHERE paid_at IS NOT NULL AND refunded=0;
-- @phase fk
ALTER TABLE public.order_benefit_facts ADD FOREIGN KEY(order_id) REFERENCES public.orders(id) ON DELETE CASCADE;

-- @phase idx
CREATE INDEX order_benefit_loyalty_pending ON public.order_benefit_facts(project_id,order_id) WHERE loyalty_revision<revision;
CREATE INDEX order_benefit_affiliate_pending ON public.order_benefit_facts(project_id,order_id) WHERE affiliate_revision<revision;
