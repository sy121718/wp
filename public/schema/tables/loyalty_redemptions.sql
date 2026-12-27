-- table: loyalty_redemptions
-- @phase ddl
CREATE TABLE public.loyalty_redemptions (
 id uuid PRIMARY KEY, project_id uuid NOT NULL, site_id uuid NOT NULL, user_id bigint NOT NULL, points bigint NOT NULL CHECK(points>0), amount bigint NOT NULL CHECK(amount>0), coupon_id bigint NOT NULL, coupon_code text NOT NULL, expires_at timestamptz NOT NULL,
 create_time timestamptz NOT NULL DEFAULT now(), update_time timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE public.loyalty_redemptions ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.loyalty_redemptions FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.loyalty_redemptions USING(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid) WITH CHECK(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid);
-- @phase idx
CREATE INDEX loyalty_redemptions_scope ON public.loyalty_redemptions(project_id,site_id);

-- @phase fk
ALTER TABLE public.loyalty_redemptions ADD FOREIGN KEY(project_id,site_id,user_id) REFERENCES public.loyalty_accounts(project_id,site_id,user_id);
