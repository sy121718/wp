-- table: livechat_conversations（访客在线客服会话表，带工程隔离 RLS）

-- @phase pre
CREATE SEQUENCE public.livechat_conversations_short_code_seq
    START WITH 101
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 16;

-- @phase ddl
CREATE TABLE public.livechat_conversations (
    id uuid NOT NULL,
    project_id uuid NOT NULL,
    short_code integer NOT NULL,
    visitor_key character varying(96) NOT NULL,
    visitor_name character varying(120) DEFAULT ''::character varying NOT NULL,
    visitor_contact character varying(120) DEFAULT ''::character varying NOT NULL,
    source_url character varying(512) DEFAULT ''::character varying NOT NULL,
    status character varying(24) DEFAULT 'bot_auto'::character varying NOT NULL,
    assigned_admin_id bigint DEFAULT 0 NOT NULL,
    tried_admin_ids_json jsonb DEFAULT '[]'::jsonb NOT NULL,
    assign_deadline_at timestamp with time zone,
    im_bot_id character varying(64) DEFAULT ''::character varying NOT NULL,
    im_external_user_id character varying(200) DEFAULT ''::character varying NOT NULL,
    im_chat_id character varying(128) DEFAULT ''::character varying NOT NULL,
    ai_tokens_used integer DEFAULT 0 NOT NULL,
    last_message_preview character varying(240) DEFAULT ''::character varying NOT NULL,
    last_message_at timestamp with time zone DEFAULT now() NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL
);

ALTER SEQUENCE public.livechat_conversations_short_code_seq OWNED BY public.livechat_conversations.short_code;

ALTER TABLE ONLY public.livechat_conversations FORCE ROW LEVEL SECURITY;
ALTER TABLE public.livechat_conversations ENABLE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.livechat_conversations
    USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))
    WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.livechat_conversations
    ADD CONSTRAINT livechat_conversations_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.livechat_conversations
    ADD CONSTRAINT uk_livechat_conv_project_code UNIQUE (project_id, short_code);

-- @phase idx
CREATE UNIQUE INDEX uk_livechat_conv_open_visitor ON public.livechat_conversations USING btree (project_id, visitor_key) WHERE ((status)::text <> 'closed'::text);

CREATE INDEX idx_livechat_conv_project_status_time ON public.livechat_conversations USING btree (project_id, status, last_message_at DESC);

CREATE INDEX idx_livechat_conv_project_visitor ON public.livechat_conversations USING btree (project_id, visitor_key);

CREATE INDEX idx_livechat_conv_assigned_status ON public.livechat_conversations USING btree (assigned_admin_id, status);

CREATE INDEX idx_livechat_conv_pending_deadline ON public.livechat_conversations USING btree (status, assign_deadline_at) WHERE ((status)::text = 'pending_agent'::text);

CREATE INDEX idx_livechat_conv_im_chat ON public.livechat_conversations USING btree (im_bot_id, im_chat_id) WHERE ((im_chat_id)::text <> ''::text);

-- @phase fk
ALTER TABLE ONLY public.livechat_conversations
    ADD CONSTRAINT livechat_conversations_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.livechat_conversations IS '访客在线客服会话表（含短号、分配客服、超时重派与IM桥接上下文）；按工程隔离 RLS';
