-- table: ai_memory_setting
-- @phase ddl
CREATE TABLE public.ai_memory_setting (
    owner_id bigint NOT NULL CHECK (owner_id > 0),
    project_id varchar(64) NOT NULL,
    site_id varchar(64) NOT NULL,
    paused boolean NOT NULL DEFAULT false,
    CHECK (project_id <> '' OR site_id = '')
);
-- @phase constr
ALTER TABLE ONLY public.ai_memory_setting ADD CONSTRAINT ai_memory_setting_pkey PRIMARY KEY (owner_id, project_id, site_id);
-- @phase comment
COMMENT ON TABLE public.ai_memory_setting IS '个人长期记忆开关，精确到本人、工程及站点，缺省只处理用户主动表达的长期偏好和记忆请求';
