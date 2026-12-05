-- table: setting_audit_logs（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase ddl
-- 设置变更审计：追加式，禁止改删。全站各模块的设置修改都写这里。
CREATE TABLE public.setting_audit_logs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid,
    module text NOT NULL,
    setting_key text NOT NULL,
    old_value text DEFAULT ''::text NOT NULL,
    new_value text DEFAULT ''::text NOT NULL,
    operator_id text DEFAULT ''::text NOT NULL,
    operator_name text DEFAULT ''::text NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT ck_setting_audit_keys CHECK (((btrim(module) <> ''::text) AND (btrim(setting_key) <> ''::text)))
);

CREATE TRIGGER trg_setting_audit_logs_append_only BEFORE DELETE OR UPDATE ON public.setting_audit_logs FOR EACH ROW EXECUTE FUNCTION public.master_data_changes_append_only();

-- 工程隔离：project_id 可空（全站设置的审计行），用「全局行逃生」谓词。
ALTER TABLE ONLY public.setting_audit_logs FORCE ROW LEVEL SECURITY;

ALTER TABLE public.setting_audit_logs ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.setting_audit_logs USING (((project_id IS NULL) OR (project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))) WITH CHECK (((project_id IS NULL) OR (project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)));

-- @phase constr
ALTER TABLE ONLY public.setting_audit_logs
    ADD CONSTRAINT setting_audit_logs_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_setting_audit_logs_project ON public.setting_audit_logs USING btree (project_id, create_time DESC);

CREATE INDEX idx_setting_audit_logs_key ON public.setting_audit_logs USING btree (module, setting_key, create_time DESC);

-- @phase comment
COMMENT ON TABLE public.setting_audit_logs IS '设置变更审计（追加式，禁止改删）：谁在什么时候把哪个模块的哪项设置从什么改成什么';

COMMENT ON COLUMN public.setting_audit_logs.module IS '设置归属模块标识（如 fx）';

COMMENT ON COLUMN public.setting_audit_logs.setting_key IS '设置项键（模块内唯一语义标识）';
