-- table: mail_segments（联系人分群：只存条件树，不存结果）

-- @phase pre
CREATE SEQUENCE public.mail_segments_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- @phase ddl
CREATE TABLE public.mail_segments (
    id bigint NOT NULL,
    name character varying(150) NOT NULL,
    condition_json jsonb NOT NULL,
    status character varying(16) DEFAULT 'active'::character varying NOT NULL,
    member_count integer DEFAULT 0 NOT NULL,
    counted_at timestamp with time zone,
    create_time timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    update_time timestamp with time zone,
    last_scanned_contact_id bigint DEFAULT 0 NOT NULL,
    watermark_update_time timestamp with time zone
);

ALTER SEQUENCE public.mail_segments_id_seq OWNED BY public.mail_segments.id;

ALTER TABLE ONLY public.mail_segments ALTER COLUMN id SET DEFAULT nextval('public.mail_segments_id_seq'::regclass);

-- @phase constr
ALTER TABLE ONLY public.mail_segments
    ADD CONSTRAINT mail_segments_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_mail_segments_status ON public.mail_segments USING btree (status);

-- @phase comment
COMMENT ON COLUMN public.mail_segments.condition_json IS '条件树 JSON（白名单字段 + 参数化编译），member_count 为预览缓存';
