-- table: mail_provider_events（投递商入站事件，幂等去重）

-- @phase pre
CREATE SEQUENCE public.mail_provider_events_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- @phase ddl
CREATE TABLE public.mail_provider_events (
    id bigint NOT NULL,
    account_id bigint NOT NULL,
    provider character varying(32) DEFAULT ''::character varying NOT NULL,
    provider_event_id character varying(191) DEFAULT ''::character varying NOT NULL,
    event_type character varying(16) NOT NULL,
    email character varying(254) DEFAULT ''::character varying NOT NULL,
    provider_msg_id character varying(191),
    bounce_class character varying(16),
    reason text,
    raw_payload text,
    create_time timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);

ALTER SEQUENCE public.mail_provider_events_id_seq OWNED BY public.mail_provider_events.id;

ALTER TABLE ONLY public.mail_provider_events ALTER COLUMN id SET DEFAULT nextval('public.mail_provider_events_id_seq'::regclass);

-- @phase constr
ALTER TABLE ONLY public.mail_provider_events
    ADD CONSTRAINT mail_provider_events_pkey PRIMARY KEY (id);

CREATE UNIQUE INDEX idx_mail_provider_events_dedupe ON public.mail_provider_events USING btree (provider, provider_event_id) WHERE (provider_event_id <> ''::character varying);

-- @phase idx
CREATE INDEX idx_mail_provider_events_account ON public.mail_provider_events USING btree (account_id, create_time DESC);

CREATE INDEX idx_mail_provider_events_email ON public.mail_provider_events USING btree (lower(email));

-- @phase comment
COMMENT ON COLUMN public.mail_provider_events.raw_payload IS '厂商原始回调，截断到 8000 字符，用于排障与审计';
