-- table: sys_security_events（平台级脱敏 WAF 观察记录，可按保留策略清理）
-- @phase ddl
CREATE TABLE public.sys_security_events (
    id uuid NOT NULL,
    request_id varchar(128) NOT NULL,
    route varchar(512) NOT NULL,
    method varchar(16) NOT NULL,
    client_ip varchar(64) NOT NULL,
    country_code varchar(2) DEFAULT '' NOT NULL,
    body_inspection varchar(32) NOT NULL,
    matches jsonb DEFAULT '[]'::jsonb NOT NULL,
    inspection_error boolean DEFAULT false NOT NULL,
    create_time timestamptz DEFAULT now() NOT NULL,
    update_time timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT ck_security_matches_array CHECK (jsonb_typeof(matches) = 'array'),
    CONSTRAINT ck_security_country CHECK (country_code = '' OR country_code ~ '^[A-Z]{2}$'),
    CONSTRAINT ck_security_coverage CHECK (body_inspection IN ('none','full','multipart','too_large','unsupported','read_error','engine_error','metadata_limit'))
);
-- @phase constr
ALTER TABLE ONLY public.sys_security_events ADD CONSTRAINT sys_security_events_pkey PRIMARY KEY (id);
-- @phase idx
CREATE INDEX idx_security_events_time ON public.sys_security_events (create_time DESC,id DESC);
CREATE INDEX idx_security_events_request ON public.sys_security_events (request_id);
CREATE INDEX idx_security_events_coverage ON public.sys_security_events (body_inspection,create_time DESC);
CREATE INDEX idx_security_events_matches ON public.sys_security_events USING gin (matches);
-- @phase comment
COMMENT ON TABLE public.sys_security_events IS '脱敏观察事件：不存请求正文、请求头、原始 URL、查询值或规则命中原文';
COMMENT ON COLUMN public.sys_security_events.country_code IS '离线 IP 国家定位结果；空值代表历史记录、地址不可定位或未配置离线库';
