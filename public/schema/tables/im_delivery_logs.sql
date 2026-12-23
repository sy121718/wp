-- table: im_delivery_logs（IM 消息投递审计流水表）

-- @phase pre
CREATE SEQUENCE public.im_delivery_logs_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- @phase ddl
CREATE TABLE public.im_delivery_logs (
    id bigint NOT NULL,
    project_id uuid,
    bot_id uuid NOT NULL,
    job_id uuid,
    biz_type character varying(32) NOT NULL,
    target_type character varying(16) NOT NULL,
    target_id character varying(256) NOT NULL,
    title character varying(200) DEFAULT ''::character varying NOT NULL,
    content_preview text DEFAULT ''::text NOT NULL,
    status character varying(16) NOT NULL,
    platform_msg_id character varying(200) DEFAULT ''::character varying NOT NULL,
    error_msg text DEFAULT ''::text NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE ONLY public.im_delivery_logs FORCE ROW LEVEL SECURITY;
ALTER TABLE public.im_delivery_logs ENABLE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.im_delivery_logs
    USING (((project_id IS NULL) OR (project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)))
    WITH CHECK (((project_id IS NULL) OR (project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)));

ALTER SEQUENCE public.im_delivery_logs_id_seq OWNED BY public.im_delivery_logs.id;

ALTER TABLE ONLY public.im_delivery_logs ALTER COLUMN id SET DEFAULT nextval('public.im_delivery_logs_id_seq'::regclass);

-- @phase constr
ALTER TABLE ONLY public.im_delivery_logs
    ADD CONSTRAINT im_delivery_logs_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_im_delivery_logs_created ON public.im_delivery_logs USING btree (create_time DESC);

CREATE INDEX idx_im_delivery_logs_bot_created ON public.im_delivery_logs USING btree (bot_id, create_time DESC);

CREATE INDEX idx_im_delivery_logs_project_created ON public.im_delivery_logs USING btree (project_id, create_time DESC);

-- @phase fk
ALTER TABLE ONLY public.im_delivery_logs
    ADD CONSTRAINT im_delivery_logs_bot_id_fkey FOREIGN KEY (bot_id) REFERENCES public.im_bots(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.im_delivery_logs IS 'IM 消息投递审计流水（测试发送 / 定时日报 / 实时告警）';
