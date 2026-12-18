-- table: livechat_agents（管理员/销售客服在线状态与并发计数表）

-- @phase ddl
CREATE TABLE public.livechat_agents (
    admin_user_id bigint NOT NULL,
    presence character varying(16) DEFAULT 'online'::character varying NOT NULL,
    max_concurrent integer DEFAULT 0 NOT NULL,
    consecutive_timeouts integer DEFAULT 0 NOT NULL,
    last_active_at timestamp with time zone,
    update_time timestamp with time zone DEFAULT now() NOT NULL
);

-- @phase constr
ALTER TABLE ONLY public.livechat_agents
    ADD CONSTRAINT livechat_agents_pkey PRIMARY KEY (admin_user_id);

-- @phase comment
COMMENT ON TABLE public.livechat_agents IS '在线客服坐席状态、连续超时次数与并发控制表';
