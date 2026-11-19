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
    page_path character varying(500) DEFAULT ''::character varying NOT NULL,
    form_node_id character varying(64) DEFAULT ''::character varying NOT NULL,
    payload jsonb NOT NULL,
    visitor_ip_hash character varying(64) DEFAULT ''::character varying NOT NULL,
    locale character varying(16) DEFAULT ''::character varying NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT ck_site_form_submissions_page_path_len CHECK (((char_length(page_path) <= 500) AND (char_length(form_node_id) <= 64))),
    CONSTRAINT ck_site_form_submissions_payload_is_object CHECK ((jsonb_typeof(payload) = 'object'::text))
);

ALTER TABLE ONLY public.site_form_submissions FORCE ROW LEVEL SECURITY;

ALTER SEQUENCE public.site_form_submissions_id_seq OWNED BY public.site_form_submissions.id;

ALTER TABLE ONLY public.site_form_submissions ALTER COLUMN id SET DEFAULT nextval('public.site_form_submissions_id_seq'::regclass);

ALTER TABLE public.site_form_submissions ENABLE ROW LEVEL SECURITY;

CREATE POLICY p_site_form_submissions_project ON public.site_form_submissions USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.site_form_submissions
    ADD CONSTRAINT site_form_submissions_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_site_form_submissions_recent ON public.site_form_submissions USING btree (project_id, create_time DESC);

CREATE INDEX idx_site_form_submissions_page ON public.site_form_submissions USING btree (project_id, page_path, create_time DESC);

-- @phase comment
COMMENT ON TABLE public.site_form_submissions IS '站点表单提交（core.form 收件箱）：可视化表单的访客提交统一落这里，后台按工程/页面查看；project_id 受 RLS 隔离';

COMMENT ON COLUMN public.site_form_submissions.id IS '纯内部流水主键，不对外暴露';

COMMENT ON COLUMN public.site_form_submissions.page_path IS '提交来源页路径（发布页 URL path，上限 500 与 redirects 口径一致）；拿不到时为空串';

COMMENT ON COLUMN public.site_form_submissions.form_node_id IS '表单节点 ID（构建器节点 id）：同一页面多个表单的区分依据；预览外场景可空';

COMMENT ON COLUMN public.site_form_submissions.payload IS '字段名 → 字段值的对象（服务端按表单节点声明做键白名单与长度上限后原样入库）；jsonb 便于后台按键检索';

COMMENT ON COLUMN public.site_form_submissions.visitor_ip_hash IS '来源 IP 的带盐哈希（与 comments.author_ip_hash 同口径，不存明文）；用途只有防刷排查';

COMMENT ON COLUMN public.site_form_submissions.locale IS '提交时的请求语言（zh-CN / en-US），用于后台列表按语言过滤；空串 = 未识别';
