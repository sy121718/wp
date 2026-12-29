-- table: loyalty_lots
-- @phase ddl
CREATE TABLE public.loyalty_lots (
 id uuid PRIMARY KEY, project_id uuid NOT NULL, site_id uuid NOT NULL, user_id bigint NOT NULL, order_id bigint NOT NULL,
 currency text NOT NULL, original_basis bigint NOT NULL CHECK(original_basis>=0), original_total bigint NOT NULL CHECK(original_total>=0), granted bigint NOT NULL CHECK(granted>=0), debt_offset bigint NOT NULL DEFAULT 0 CHECK(debt_offset>=0), reversed bigint NOT NULL DEFAULT 0 CHECK(reversed>=0), spent bigint NOT NULL DEFAULT 0 CHECK(spent>=0), expired bigint NOT NULL DEFAULT 0 CHECK(expired>=0), fact_revision bigint NOT NULL DEFAULT 0, expires_at timestamptz NOT NULL, UNIQUE(project_id,site_id,order_id),
 create_time timestamptz NOT NULL DEFAULT now(), update_time timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE public.loyalty_lots ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.loyalty_lots FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.loyalty_lots USING(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid) WITH CHECK(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid);
-- @phase idx
-- 按账户锁定积分批次，并保留工程和站点前缀供过期扫描。
CREATE INDEX loyalty_lots_account ON public.loyalty_lots(project_id,site_id,user_id);

-- @phase fk
ALTER TABLE public.loyalty_lots ADD FOREIGN KEY(project_id,site_id,user_id) REFERENCES public.loyalty_accounts(project_id,site_id,user_id);
