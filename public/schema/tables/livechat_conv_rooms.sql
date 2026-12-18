-- table: livechat_conv_rooms（在线客服专属群聊映射表，支持改派后公海接回与多群独立解散）

-- @phase ddl
CREATE TABLE public.livechat_conv_rooms (
    project_id uuid NOT NULL,
    im_bot_id character varying(64) NOT NULL,
    im_chat_id character varying(128) NOT NULL,
    conversation_id uuid NOT NULL,
    visitor_key character varying(96) NOT NULL,
    admin_user_id bigint DEFAULT 0 NOT NULL,
    external_user_id character varying(200) DEFAULT ''::character varying NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE ONLY public.livechat_conv_rooms FORCE ROW LEVEL SECURITY;
ALTER TABLE ONLY public.livechat_conv_rooms ENABLE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.livechat_conv_rooms
    USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))
    WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.livechat_conv_rooms
    ADD CONSTRAINT livechat_conv_rooms_pkey PRIMARY KEY (im_bot_id, im_chat_id);

-- @phase idx
CREATE INDEX idx_livechat_rooms_conv ON public.livechat_conv_rooms USING btree (project_id, conversation_id);

CREATE INDEX idx_livechat_rooms_visitor_admin ON public.livechat_conv_rooms USING btree (project_id, visitor_key, admin_user_id, update_time DESC);

-- @phase fk
ALTER TABLE ONLY public.livechat_conv_rooms
    ADD CONSTRAINT livechat_conv_rooms_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.livechat_conv_rooms
    ADD CONSTRAINT livechat_conv_rooms_conv_id_fkey FOREIGN KEY (conversation_id) REFERENCES public.livechat_conversations(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.livechat_conv_rooms IS '在线客服专属群聊与访客/会话/销售映射表，支持未接上可接回与独立解散；按工程隔离 RLS';
