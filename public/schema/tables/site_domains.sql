-- table: site_domains（站点绑定域名：主域与别名共用全局主键 domain）

-- @phase ddl
CREATE TABLE public.site_domains (
    domain text NOT NULL,
    project_id uuid NOT NULL,
    site_id uuid NOT NULL,
    purpose text DEFAULT 'storefront'::text NOT NULL,
    is_primary boolean DEFAULT false NOT NULL,
    claim_revision bigint DEFAULT 1 NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT site_domains_purpose_check CHECK ((purpose = 'storefront'::text)),
    CONSTRAINT site_domains_domain_check CHECK (((char_length(domain) > 0) AND (char_length(domain) <= 253) AND (domain = lower(domain))))
);

ALTER TABLE ONLY public.site_domains FORCE ROW LEVEL SECURITY;

ALTER TABLE public.site_domains ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.site_domains USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.site_domains
    ADD CONSTRAINT site_domains_pkey PRIMARY KEY (domain);

-- @phase idx
CREATE UNIQUE INDEX uq_site_domains_site_primary ON public.site_domains USING btree (site_id) WHERE (is_primary = true);

CREATE INDEX idx_site_domains_project_site ON public.site_domains USING btree (project_id, site_id);

-- @phase fk
ALTER TABLE ONLY public.site_domains
    ADD CONSTRAINT site_domains_site_project_fkey FOREIGN KEY (site_id, project_id) REFERENCES public.sites(id, project_id) ON DELETE CASCADE;

ALTER TABLE ONLY public.site_domains
    ADD CONSTRAINT site_domains_domain_claim_fkey FOREIGN KEY (domain, purpose) REFERENCES public.domain_claims(domain, purpose);

-- @phase comment
COMMENT ON TABLE public.site_domains IS '访客站点绑定域名：主域与别名共用 domain 主键，引用 domain_claims(domain, storefront) 确保与管理域名互斥';
COMMENT ON COLUMN public.site_domains.claim_revision IS '对应 domain_claims 的归属代次，不重复存储验证状态';
