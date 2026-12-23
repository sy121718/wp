-- table: sys_audit_logs（后台操作审计日志：追加式，禁止改删）

-- @phase ddl
-- 控制面平台级审计流水：记录管理员写操作、登录登出与导出下载，不属单一业务工程，故不设强制 RLS（project_id 可空供筛选）。
CREATE TABLE public.sys_audit_logs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid,
    operator_id bigint DEFAULT 0 NOT NULL,
    operator_name text DEFAULT ''::text NOT NULL,
    method character varying(16) NOT NULL,
    path text NOT NULL,
    module character varying(64) DEFAULT ''::character varying NOT NULL,
    action character varying(64) DEFAULT ''::character varying NOT NULL,
    status_code integer DEFAULT 0 NOT NULL,
    latency_ms bigint DEFAULT 0 NOT NULL,
    client_ip character varying(64) DEFAULT ''::character varying NOT NULL,
    user_agent text DEFAULT ''::text NOT NULL,
    query_summary text DEFAULT ''::text NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT ck_sys_audit_logs_method CHECK ((btrim((method)::text) <> ''::text)),
    CONSTRAINT ck_sys_audit_logs_path CHECK ((btrim(path) <> ''::text)),
    CONSTRAINT ck_sys_audit_logs_latency CHECK ((latency_ms >= 0))
);

CREATE TRIGGER trg_sys_audit_logs_append_only BEFORE DELETE OR UPDATE ON public.sys_audit_logs FOR EACH ROW EXECUTE FUNCTION public.master_data_changes_append_only();

-- @phase constr
ALTER TABLE ONLY public.sys_audit_logs
    ADD CONSTRAINT sys_audit_logs_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_sys_audit_logs_time ON public.sys_audit_logs USING btree (create_time DESC);

CREATE INDEX idx_sys_audit_logs_operator ON public.sys_audit_logs USING btree (operator_id, create_time DESC);

CREATE INDEX idx_sys_audit_logs_module ON public.sys_audit_logs USING btree (module, create_time DESC);

CREATE INDEX idx_sys_audit_logs_project ON public.sys_audit_logs USING btree (project_id, create_time DESC);

-- @phase comment
COMMENT ON TABLE public.sys_audit_logs IS '后台操作审计日志（追加式，禁止改删）：记录每位管理员的写操作、登录登出与导出下载';

COMMENT ON COLUMN public.sys_audit_logs.operator_id IS '操作人管理员 ID（未登录态如登录失败为 0）';

COMMENT ON COLUMN public.sys_audit_logs.operator_name IS '操作人名称或登录名快照';

COMMENT ON COLUMN public.sys_audit_logs.query_summary IS '脱敏后的请求摘要（排除密码、令牌、密钥等敏感参数）';
