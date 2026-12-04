-- table: sys_i18n（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase pre
CREATE SEQUENCE public.sys_i18n_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- @phase ddl
CREATE TABLE public.sys_i18n (
    id bigint NOT NULL,
    item_key character varying(100) NOT NULL,
    lang character varying(10) NOT NULL,
    item_value text NOT NULL,
    http_code integer DEFAULT 0,
    status smallint DEFAULT 1 NOT NULL,
    create_time timestamp with time zone,
    update_time timestamp with time zone,
    category character varying(20),
    remark character varying(200),
    scope character varying(20) DEFAULT 'admin_ui'::character varying NOT NULL,
    customized boolean DEFAULT false NOT NULL,
    seeded boolean DEFAULT false NOT NULL
);

ALTER SEQUENCE public.sys_i18n_id_seq OWNED BY public.sys_i18n.id;

ALTER TABLE ONLY public.sys_i18n ALTER COLUMN id SET DEFAULT nextval('public.sys_i18n_id_seq'::regclass);

-- @phase constr
ALTER TABLE ONLY public.sys_i18n
    ADD CONSTRAINT sys_i18n_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.sys_i18n
    ADD CONSTRAINT uk_sys_i18n_key_lang UNIQUE (item_key, lang);

ALTER TABLE ONLY public.sys_i18n
    ADD CONSTRAINT ck_sys_i18n_scope CHECK (scope::text = ANY (ARRAY['response'::text, 'enum'::text, 'admin_ui'::text, 'site_ui'::text]));

-- @phase idx
CREATE INDEX idx_sys_i18n_category ON public.sys_i18n USING btree (category);

CREATE INDEX idx_sys_i18n_status ON public.sys_i18n USING btree (status);

CREATE INDEX idx_sys_i18n_scope ON public.sys_i18n USING btree (scope);

CREATE INDEX idx_sys_i18n_seeded ON public.sys_i18n USING btree (seeded) WHERE seeded;

-- @phase comment
COMMENT ON TABLE public.sys_i18n IS 'i18n 国际化配置表';

COMMENT ON COLUMN public.sys_i18n.item_key IS '文案键';

COMMENT ON COLUMN public.sys_i18n.lang IS '语言代码';

COMMENT ON COLUMN public.sys_i18n.item_value IS '文案值';

COMMENT ON COLUMN public.sys_i18n.http_code IS 'HTTP 状态码';

