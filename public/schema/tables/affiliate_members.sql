-- table: affiliate_members
-- @phase ddl
CREATE TABLE public.affiliate_members (id uuid PRIMARY KEY, project_id uuid NOT NULL, site_id uuid NOT NULL, user_id bigint NOT NULL CHECK(user_id>0), code text NOT NULL, status text NOT NULL CHECK(status IN ('pending','approved','paused')), approved_at timestamptz, UNIQUE(project_id,site_id,user_id), UNIQUE(project_id,site_id,code), UNIQUE(id,project_id,site_id), create_time timestamptz NOT NULL DEFAULT now(), update_time timestamptz NOT NULL DEFAULT now());
ALTER TABLE public.affiliate_members ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.affiliate_members FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.affiliate_members USING(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid) WITH CHECK(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid);
-- @phase idx
CREATE INDEX affiliate_members_scope ON public.affiliate_members(project_id,site_id);

-- @phase fk
ALTER TABLE public.affiliate_members ADD FOREIGN KEY(site_id,project_id) REFERENCES public.sites(id,project_id);
ALTER TABLE public.affiliate_members ADD FOREIGN KEY(user_id) REFERENCES public.users(id);
