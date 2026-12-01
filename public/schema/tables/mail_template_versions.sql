-- table: mail_template_versions（模板历史版本，保留最近 20 个）

-- @phase pre
CREATE SEQUENCE public.mail_template_versions_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- @phase ddl
CREATE TABLE public.mail_template_versions (
    id bigint NOT NULL,
    template_id bigint NOT NULL,
    version bigint NOT NULL,
    subject character varying(255) DEFAULT ''::character varying NOT NULL,
    body_html text DEFAULT ''::text NOT NULL,
    body_text text DEFAULT ''::text NOT NULL,
    body_json jsonb,
    create_by bigint DEFAULT 0 NOT NULL,
    create_time timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);

ALTER SEQUENCE public.mail_template_versions_id_seq OWNED BY public.mail_template_versions.id;

ALTER TABLE ONLY public.mail_template_versions ALTER COLUMN id SET DEFAULT nextval('public.mail_template_versions_id_seq'::regclass);

-- @phase constr
ALTER TABLE ONLY public.mail_template_versions
    ADD CONSTRAINT mail_template_versions_pkey PRIMARY KEY (id);

CREATE UNIQUE INDEX idx_mail_template_versions_ver ON public.mail_template_versions USING btree (template_id, version);

-- @phase idx
CREATE INDEX idx_mail_template_versions_template ON public.mail_template_versions USING btree (template_id, version DESC);
