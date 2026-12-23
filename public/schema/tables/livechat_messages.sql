-- table: livechat_messages（在线客服消息明细表，带工程隔离 RLS）

-- @phase pre
CREATE SEQUENCE public.livechat_messages_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- @phase ddl
CREATE TABLE public.livechat_messages (
    id bigint NOT NULL,
    project_id uuid NOT NULL,
    conversation_id uuid NOT NULL,
    sender_type character varying(16) NOT NULL,
    sender_id character varying(64) DEFAULT ''::character varying NOT NULL,
    sender_name character varying(120) DEFAULT ''::character varying NOT NULL,
    content text DEFAULT ''::text NOT NULL,
    im_bot_id character varying(64) DEFAULT ''::character varying NOT NULL,
    im_msg_id character varying(200) DEFAULT ''::character varying NOT NULL,
    ai_tokens_used integer DEFAULT 0 NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL
);

ALTER SEQUENCE public.livechat_messages_id_seq OWNED BY public.livechat_messages.id;

ALTER TABLE ONLY public.livechat_messages ALTER COLUMN id SET DEFAULT nextval('public.livechat_messages_id_seq'::regclass);

ALTER TABLE ONLY public.livechat_messages FORCE ROW LEVEL SECURITY;
ALTER TABLE public.livechat_messages ENABLE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.livechat_messages
    USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))
    WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.livechat_messages
    ADD CONSTRAINT livechat_messages_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_livechat_msg_conv_id ON public.livechat_messages USING btree (conversation_id, id);

CREATE INDEX idx_livechat_msg_im_ref ON public.livechat_messages USING btree (im_bot_id, im_msg_id) WHERE ((im_msg_id)::text <> ''::text);

-- @phase fk
ALTER TABLE ONLY public.livechat_messages
    ADD CONSTRAINT livechat_messages_conv_id_fkey FOREIGN KEY (conversation_id) REFERENCES public.livechat_conversations(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.livechat_messages
    ADD CONSTRAINT livechat_messages_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.livechat_messages IS '在线客服消息明细与IM引用消息映射表；按工程隔离 RLS';
