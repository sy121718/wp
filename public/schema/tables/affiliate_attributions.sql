-- table: affiliate_attributions
-- @phase ddl
CREATE TABLE public.affiliate_attributions (id uuid PRIMARY KEY, project_id uuid NOT NULL, site_id uuid NOT NULL, affiliate_id uuid NOT NULL, actor_hash text NOT NULL, expires_at timestamptz NOT NULL, UNIQUE(id,project_id,site_id), create_time timestamptz NOT NULL DEFAULT now(), update_time timestamptz NOT NULL DEFAULT now());
ALTER TABLE public.affiliate_attributions ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.affiliate_attributions FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.affiliate_attributions USING(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid) WITH CHECK(project_id=NULLIF(current_setting('app.project_id',true),'')::uuid);
-- @phase idx
CREATE INDEX affiliate_attributions_scope ON public.affiliate_attributions(project_id,site_id);
-- @phase fk
ALTER TABLE public.affiliate_attributions ADD FOREIGN KEY(affiliate_id,project_id,site_id) REFERENCES public.affiliate_members(id,project_id,site_id);
