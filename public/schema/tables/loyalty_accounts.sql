-- table: loyalty_accounts
-- @phase ddl
CREATE TABLE public.loyalty_accounts (
 id uuid PRIMARY KEY, project_id uuid NOT NULL, site_id uuid NOT NULL, user_id bigint NOT NULL CHECK(user_id>0), balance bigint NOT NULL DEFAULT 0, UNIQUE(project_id,site_id,user_id), UNIQUE(id,project_id,site_id),
 create_time timestamptz NOT NULL DEFAULT now(), update_time timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE public.loyalty_accounts ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.loyalty_accounts FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.loyalty_accounts USING(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid) WITH CHECK(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid);
-- @phase idx
CREATE INDEX loyalty_accounts_scope ON public.loyalty_accounts(project_id,site_id);

-- @phase fk
ALTER TABLE public.loyalty_accounts ADD FOREIGN KEY(site_id,project_id) REFERENCES public.sites(id,project_id);
ALTER TABLE public.loyalty_accounts ADD FOREIGN KEY(user_id) REFERENCES public.users(id);
