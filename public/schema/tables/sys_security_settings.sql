-- table: sys_security_settings（平台级 WAF 观察策略，仅超级管理员管理）
-- @phase ddl
CREATE TABLE public.sys_security_settings (
    id uuid NOT NULL,
    singleton boolean DEFAULT true NOT NULL,
    version bigint DEFAULT 1 NOT NULL,
    enabled boolean DEFAULT true NOT NULL,
    body_limit bigint DEFAULT 1048576 NOT NULL,
    paranoia_level integer DEFAULT 1 NOT NULL,
    update_by bigint DEFAULT 0 NOT NULL,
    create_time timestamptz DEFAULT now() NOT NULL,
    update_time timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT ck_security_singleton CHECK (singleton),
    CONSTRAINT ck_security_version CHECK (version > 0),
    CONSTRAINT ck_security_body_limit CHECK (body_limit BETWEEN 65536 AND 2097152),
    CONSTRAINT ck_security_paranoia CHECK (paranoia_level BETWEEN 1 AND 4)
);
-- @phase constr
ALTER TABLE ONLY public.sys_security_settings ADD CONSTRAINT sys_security_settings_pkey PRIMARY KEY (id);
ALTER TABLE ONLY public.sys_security_settings ADD CONSTRAINT sys_security_settings_singleton UNIQUE (singleton);
-- @phase data
INSERT INTO public.sys_security_settings (id) VALUES ('64da5131-09ec-49c3-9f4a-d02d7952bf2e') ON CONFLICT DO NOTHING;
-- @phase comment
COMMENT ON TABLE public.sys_security_settings IS '平台级 Coraza/CRS 观察策略，不提供拦截模式或任意规则执行';
