-- @phase ddl
CREATE TABLE public.membership_contents (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL,
    site_id uuid NOT NULL,
    title varchar(150) NOT NULL CHECK (btrim(title) <> ''),
    body text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 30000),
    tier_id bigint,
    product_id uuid,
    delay_days integer NOT NULL DEFAULT 0 CHECK (delay_days BETWEEN 0 AND 36500),
    valid_days integer NOT NULL DEFAULT 0 CHECK (valid_days BETWEEN 0 AND 36500),
    enabled boolean NOT NULL DEFAULT false,
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((tier_id IS NULL) <> (product_id IS NULL))
);
ALTER TABLE public.membership_contents ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.membership_contents FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.membership_contents USING (project_id = NULLIF(current_setting('app.project_id',true),'')::uuid) WITH CHECK (project_id = NULLIF(current_setting('app.project_id',true),'')::uuid);

-- @phase idx
CREATE INDEX idx_membership_content_site ON public.membership_contents(project_id,site_id,updated_at DESC,id);

-- @phase fk
ALTER TABLE ONLY public.membership_contents ADD CONSTRAINT membership_content_site_fk FOREIGN KEY (site_id, project_id) REFERENCES public.sites(id, project_id) ON DELETE CASCADE;
ALTER TABLE ONLY public.membership_contents ADD CONSTRAINT membership_content_tier_fk FOREIGN KEY (tier_id) REFERENCES public.membership_tiers(id);

-- @phase comment
COMMENT ON TABLE public.membership_contents IS '站点会员文库，正文仅在动态鉴权后读取，不参与静态发布';
