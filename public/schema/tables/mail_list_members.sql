-- table: mail_list_members（列表订阅关系）

-- @phase pre
CREATE SEQUENCE public.mail_list_members_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- @phase ddl
CREATE TABLE public.mail_list_members (
    id bigint NOT NULL,
    list_id bigint NOT NULL,
    contact_id bigint NOT NULL,
    status character varying(16) DEFAULT 'active'::character varying NOT NULL,
    subscribed_at timestamp with time zone,
    unsubscribed_at timestamp with time zone,
    consent_source character varying(64),
    consent_ip character varying(50),
    create_time timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    update_time timestamp with time zone
);

ALTER SEQUENCE public.mail_list_members_id_seq OWNED BY public.mail_list_members.id;

ALTER TABLE ONLY public.mail_list_members ALTER COLUMN id SET DEFAULT nextval('public.mail_list_members_id_seq'::regclass);

-- @phase constr
ALTER TABLE ONLY public.mail_list_members
    ADD CONSTRAINT mail_list_members_pkey PRIMARY KEY (id);

CREATE UNIQUE INDEX idx_mail_list_members_unique ON public.mail_list_members USING btree (list_id, contact_id);

-- @phase idx
CREATE INDEX idx_mail_list_members_list_status ON public.mail_list_members USING btree (list_id, status);

CREATE INDEX idx_mail_list_members_contact ON public.mail_list_members USING btree (contact_id, status);

-- @phase comment
COMMENT ON COLUMN public.mail_list_members.consent_source IS '同意来源（表单 / 导入 / 偏好中心），GDPR 留痕';
