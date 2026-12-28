-- table: site_form_submissions（可视化 core.form 的统一收件箱）

-- @phase pre
CREATE SEQUENCE public.site_form_submissions_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- @phase ddl
CREATE TABLE public.site_form_submissions (
    id bigint NOT NULL,
    project_id uuid NOT NULL,
    source_site_id uuid,
    source_domain text DEFAULT ''::text NOT NULL,
    source_type text NOT NULL CHECK (source_type IN ('page', 'presentation')),
    source_id uuid NOT NULL,
    page_path character varying(500) DEFAULT ''::character varying NOT NULL,
    form_node_id text NOT NULL,
    payload jsonb NOT NULL,
    visitor_ip_hash character varying(64) DEFAULT ''::character varying NOT NULL,
    locale character varying(35) NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    status character varying(20) DEFAULT 'unread'::character varying NOT NULL,
    read_at timestamp with time zone,
    is_spam boolean DEFAULT false NOT NULL,
    CONSTRAINT ck_site_form_submissions_page_path_len CHECK ((char_length(page_path) <= 500 AND form_node_id <> '')),
    CONSTRAINT ck_site_form_submissions_payload_is_object CHECK ((jsonb_typeof(payload) = 'object'::text)),
    CONSTRAINT ck_site_form_submissions_status CHECK (((status)::text = ANY (ARRAY['unread'::text, 'read'::text, 'handled'::text])))
);

ALTER TABLE ONLY public.site_form_submissions FORCE ROW LEVEL SECURITY;

ALTER SEQUENCE public.site_form_submissions_id_seq OWNED BY public.site_form_submissions.id;

ALTER TABLE ONLY public.site_form_submissions ALTER COLUMN id SET DEFAULT nextval('public.site_form_submissions_id_seq'::regclass);

ALTER TABLE public.site_form_submissions ENABLE ROW LEVEL SECURITY;

CREATE POLICY p_site_form_submissions_project ON public.site_form_submissions USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.site_form_submissions
    ADD CONSTRAINT site_form_submissions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.site_form_submissions
    ADD CONSTRAINT site_form_submissions_scope_key UNIQUE (id, project_id, source_site_id);

-- @phase idx
CREATE INDEX idx_site_form_submissions_recent ON public.site_form_submissions USING btree (project_id, create_time DESC);

CREATE INDEX idx_site_form_submissions_site_recent ON public.site_form_submissions USING btree (project_id, source_site_id, create_time DESC);

CREATE INDEX idx_site_form_submissions_page ON public.site_form_submissions USING btree (project_id, source_type, source_id, locale, form_node_id, create_time DESC, id DESC);

CREATE INDEX idx_site_form_submissions_status ON public.site_form_submissions USING btree (project_id, status, create_time DESC, id DESC);

CREATE INDEX idx_site_form_submissions_ip_recent ON public.site_form_submissions USING btree (project_id, visitor_ip_hash, create_time DESC) WHERE ((visitor_ip_hash)::text <> ''::text);

-- @phase fk
ALTER TABLE ONLY public.site_form_submissions
    ADD CONSTRAINT site_form_submissions_source_site_project_fkey FOREIGN KEY (source_site_id, project_id) REFERENCES public.sites(id, project_id);

-- @phase comment
COMMENT ON TABLE public.site_form_submissions IS '站点表单提交（core.form 收件箱）：可视化表单的访客提交统一落这里，后台按工程/页面查看；project_id 受 RLS 隔离';

COMMENT ON COLUMN public.site_form_submissions.id IS '纯内部流水主键，不对外暴露';

COMMENT ON COLUMN public.site_form_submissions.is_spam IS '垃圾隔离标记，与原处理状态分离；恢复不自动补发通知';

COMMENT ON COLUMN public.site_form_submissions.source_type IS '激活产物来源：手工页 page 或呈现实例 presentation';

COMMENT ON COLUMN public.site_form_submissions.source_id IS '收件时的真实发布来源 ID；更改或复用网址不能移交旧活动的报名';

COMMENT ON COLUMN public.site_form_submissions.page_path IS '收件时的发布页 URL path，不作为后台收件归属标识';

COMMENT ON COLUMN public.site_form_submissions.form_node_id IS '发布产物内实际表单实例标识，包括全局块展开前缀及重复渲染序号';

COMMENT ON COLUMN public.site_form_submissions.payload IS '字段名 → 字段值的对象（服务端按表单节点声明做键白名单与长度上限后原样入库）；jsonb 便于后台按键检索';

COMMENT ON COLUMN public.site_form_submissions.visitor_ip_hash IS '来源 IP 的带盐哈希（与 comments.author_ip_hash 同口径，不存明文）；用途只有防刷排查';

COMMENT ON COLUMN public.site_form_submissions.locale IS '实际收件的激活产物语言，与该表单的发布 URL 一同冻结';
