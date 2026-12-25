-- table: mail_campaign_recipients（活动受众快照：启动时固化，发送期间分群变化不影响本次）

-- @phase pre
CREATE SEQUENCE public.mail_campaign_recipients_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- @phase ddl
CREATE TABLE public.mail_campaign_recipients (
    id bigint NOT NULL,
    campaign_id bigint NOT NULL,
    contact_id bigint NOT NULL,
    status character varying(16) DEFAULT 'pending'::character varying NOT NULL,
    dispatch_round integer DEFAULT 1 NOT NULL,
    claim_token text DEFAULT ''::text NOT NULL,
    claimed_at timestamp with time zone,
    log_id bigint,
    create_time timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    update_time timestamp with time zone
);

ALTER SEQUENCE public.mail_campaign_recipients_id_seq OWNED BY public.mail_campaign_recipients.id;

ALTER TABLE ONLY public.mail_campaign_recipients ALTER COLUMN id SET DEFAULT nextval('public.mail_campaign_recipients_id_seq'::regclass);

-- @phase constr
ALTER TABLE ONLY public.mail_campaign_recipients
    ADD CONSTRAINT mail_campaign_recipients_pkey PRIMARY KEY (id);

CREATE UNIQUE INDEX idx_mail_campaign_recipients_unique ON public.mail_campaign_recipients USING btree (campaign_id, contact_id);

-- @phase idx
CREATE INDEX idx_mail_campaign_recipients_campaign_status ON public.mail_campaign_recipients USING btree (campaign_id, status);

CREATE INDEX idx_mail_campaign_recipients_contact ON public.mail_campaign_recipients USING btree (contact_id);
