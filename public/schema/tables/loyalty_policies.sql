-- table: loyalty_policies
-- @phase ddl
CREATE TABLE public.loyalty_policies (
 site_id uuid PRIMARY KEY, project_id uuid NOT NULL, enabled boolean NOT NULL DEFAULT false, enabled_at timestamptz,
 currency text NOT NULL DEFAULT 'CNY', earn_per_100 bigint NOT NULL DEFAULT 1 CHECK(earn_per_100 BETWEEN 0 AND 10000), max_order_points bigint NOT NULL DEFAULT 10000 CHECK(max_order_points BETWEEN 1 AND 1000000000), max_balance bigint NOT NULL DEFAULT 100000 CHECK(max_balance BETWEEN 1 AND 1000000000), expiry_days int NOT NULL DEFAULT 365 CHECK(expiry_days BETWEEN 1 AND 3650), redeem_min bigint NOT NULL DEFAULT 100 CHECK(redeem_min>0), redeem_max bigint NOT NULL DEFAULT 10000 CHECK(redeem_max>=redeem_min), cents_per_point bigint NOT NULL DEFAULT 1 CHECK(cents_per_point BETWEEN 1 AND 10000), coupon_days int NOT NULL DEFAULT 30 CHECK(coupon_days BETWEEN 1 AND 365), UNIQUE(project_id,site_id),
 create_time timestamptz NOT NULL DEFAULT now(), update_time timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE public.loyalty_policies ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.loyalty_policies FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.loyalty_policies USING(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid) WITH CHECK(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid);
-- @phase idx
CREATE INDEX loyalty_policies_scope ON public.loyalty_policies(project_id,site_id);

-- @phase fk
ALTER TABLE public.loyalty_policies ADD FOREIGN KEY(site_id,project_id) REFERENCES public.sites(id,project_id);
