-- table: mail_campaign_variants（活动 A/B 变体）

-- @phase pre
CREATE SEQUENCE public.mail_campaign_variants_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- @phase ddl
CREATE TABLE public.mail_campaign_variants (
    id bigint NOT NULL,
    campaign_id bigint NOT NULL,
    label character varying(16) NOT NULL,
    subject character varying(255) DEFAULT ''::character varying NOT NULL,
    template_id bigint,
    is_winner boolean DEFAULT false NOT NULL,
    sent_count integer DEFAULT 0 NOT NULL,
    open_count integer DEFAULT 0 NOT NULL,
    click_count integer DEFAULT 0 NOT NULL,
    create_time timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    update_time timestamp with time zone
);

ALTER SEQUENCE public.mail_campaign_variants_id_seq OWNED BY public.mail_campaign_variants.id;

ALTER TABLE ONLY public.mail_campaign_variants ALTER COLUMN id SET DEFAULT nextval('public.mail_campaign_variants_id_seq'::regclass);

-- @phase constr
ALTER TABLE ONLY public.mail_campaign_variants
    ADD CONSTRAINT mail_campaign_variants_pkey PRIMARY KEY (id);

CREATE UNIQUE INDEX idx_mail_campaign_variants_label ON public.mail_campaign_variants USING btree (campaign_id, label);

-- @phase idx
CREATE INDEX idx_mail_campaign_variants_campaign ON public.mail_campaign_variants USING btree (campaign_id);
