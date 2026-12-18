-- table: im_bots（IM 机器人全局配置表）

-- @phase ddl
CREATE TABLE public.im_bots (
    id uuid NOT NULL,
    name character varying(120) NOT NULL,
    platform character varying(32) NOT NULL,
    app_id character varying(200) NOT NULL,
    secret_cipher text NOT NULL,
    base_url character varying(512) DEFAULT ''::character varying NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    remark character varying(500) DEFAULT ''::character varying NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone
);

-- @phase constr
ALTER TABLE ONLY public.im_bots
    ADD CONSTRAINT im_bots_pkey PRIMARY KEY (id);

-- @phase idx
CREATE UNIQUE INDEX idx_im_bots_name_active ON public.im_bots USING btree (name) WHERE (deleted_at IS NULL);

CREATE INDEX idx_im_bots_platform_status ON public.im_bots USING btree (platform, status);

-- @phase comment
COMMENT ON TABLE public.im_bots IS 'IM 机器人全局配置表（飞书 / 钉钉 / 企业微信智能机器人）';

COMMENT ON COLUMN public.im_bots.secret_cipher IS 'AppSecret / ClientSecret / BotSecret 密文（pkg/crypto AES-256-GCM）';
