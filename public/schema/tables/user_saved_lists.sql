-- table: user_saved_lists（访客在单个站点的心愿单与商品对比）
-- @phase ddl
CREATE TABLE public.user_saved_lists (
    project_id uuid NOT NULL,
    site_id uuid NOT NULL,
    owner_key text NOT NULL,
    contents jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(contents) = 'object'),
    expires_at timestamptz,
    update_time timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, site_id, owner_key)
);
ALTER TABLE public.user_saved_lists ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.user_saved_lists FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.user_saved_lists
    USING (project_id = NULLIF(current_setting('app.project_id',true),'')::uuid)
    WITH CHECK (project_id = NULLIF(current_setting('app.project_id',true),'')::uuid);

-- @phase idx
CREATE INDEX idx_user_saved_expiry ON public.user_saved_lists (project_id, expires_at) WHERE expires_at IS NOT NULL;

-- @phase fk
ALTER TABLE ONLY public.user_saved_lists
    ADD CONSTRAINT user_saved_lists_site_fk FOREIGN KEY (site_id, project_id) REFERENCES public.sites(id, project_id) ON DELETE CASCADE;
