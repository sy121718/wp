-- table: page_vitals（每次页面访问的最新性能快照，独立于流量明细）

-- @phase ddl
CREATE TABLE public.page_vitals (
    project_id uuid NOT NULL,
    site_id uuid NOT NULL,
    view_id varchar(32) NOT NULL CHECK (view_id ~ '^[0-9a-f]{32}$'),
    seq integer NOT NULL CHECK (seq > 0),
    path text NOT NULL CHECK (path ~ '^/' AND path !~ '[?#]' AND octet_length(path) <= 512),
    device text NOT NULL CHECK (device IN ('desktop', 'mobile', 'tablet')),
    lcp integer CHECK (lcp BETWEEN 0 AND 600000),
    inp integer CHECK (inp BETWEEN 0 AND 600000),
    cls numeric(9,6) CHECK (cls BETWEEN 0 AND 100),
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    version varchar(64) DEFAULT '' NOT NULL CHECK (version = '' OR version ~ '^[0-9a-f]{64}$'),
    CONSTRAINT page_vitals_sample_check CHECK (lcp IS NOT NULL OR inp IS NOT NULL OR cls IS NOT NULL)
);

ALTER TABLE ONLY public.page_vitals FORCE ROW LEVEL SECURITY;

ALTER TABLE public.page_vitals ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.page_vitals USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.page_vitals
    ADD CONSTRAINT page_vitals_pkey PRIMARY KEY (project_id, site_id, view_id);

-- @phase idx
CREATE INDEX idx_page_vitals_project_time ON public.page_vitals USING btree (project_id, create_time DESC);
CREATE INDEX idx_page_vitals_site_time ON public.page_vitals USING btree (project_id, site_id, create_time DESC);

-- @phase fk
ALTER TABLE ONLY public.page_vitals
    ADD CONSTRAINT page_vitals_site_project_fkey FOREIGN KEY (site_id, project_id) REFERENCES public.sites(id, project_id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.page_vitals IS '访客性能快照，按单次页面访问随机标识去重，以首次采集日归属统计窗口';
