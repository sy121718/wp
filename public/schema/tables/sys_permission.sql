-- table: sys_permission（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase pre
CREATE SEQUENCE public.sys_permission_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- @phase ddl
CREATE TABLE public.sys_permission (
    id bigint NOT NULL,
    permission_code character varying(100) NOT NULL,
    permission_name character varying(100) NOT NULL,
    module character varying(50) NOT NULL,
    api_path character varying(200) NOT NULL,
    api_method character varying(10) DEFAULT 'GET'::character varying NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    remark character varying(200),
    create_by bigint DEFAULT 0 NOT NULL,
    create_time timestamp with time zone,
    update_by bigint DEFAULT 0 NOT NULL,
    update_time timestamp with time zone
);

ALTER SEQUENCE public.sys_permission_id_seq OWNED BY public.sys_permission.id;

ALTER TABLE ONLY public.sys_permission ALTER COLUMN id SET DEFAULT nextval('public.sys_permission_id_seq'::regclass);

-- @phase constr
ALTER TABLE ONLY public.sys_permission
    ADD CONSTRAINT sys_permission_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.sys_permission
    ADD CONSTRAINT uk_sys_permission_code UNIQUE (permission_code);

-- @phase idx
CREATE INDEX idx_sys_permission_module ON public.sys_permission USING btree (module);

CREATE INDEX idx_sys_permission_status ON public.sys_permission USING btree (status);

-- @phase comment
COMMENT ON TABLE public.sys_permission IS '权限点表（非 Casbin 策略表）';

COMMENT ON COLUMN public.sys_permission.permission_code IS '权限编码，如 admin:list';

COMMENT ON COLUMN public.sys_permission.module IS '所属模块';

COMMENT ON COLUMN public.sys_permission.api_path IS '后端接口路径';

COMMENT ON COLUMN public.sys_permission.api_method IS '请求方法 GET/POST';

COMMENT ON COLUMN public.sys_permission.status IS '状态：0禁用 1启用';

COMMENT ON COLUMN public.sys_permission.create_time IS '审计 DB-018：由 timestamp 统一为 timestamptz；历史值按会话时区解释';

COMMENT ON COLUMN public.sys_permission.update_time IS '审计 DB-018：由 timestamp 统一为 timestamptz；历史值按会话时区解释';

-- @phase data
INSERT INTO public.sys_permission VALUES
	(1, 'media:download_batch', '批量下载媒体', 'media', '/api/media/download/batch', 'GET', 1, NULL, 0, '2026-11-15 20:36:53.663+08', 0, '2026-11-15 20:36:53.663+08'),
	(2, 'media:download', '下载媒体资源包', 'media', '/api/media/download', 'GET', 1, NULL, 0, '2026-11-15 20:36:53.663+08', 0, '2026-11-15 20:36:53.663+08'),
	(3, 'media:variants_generate', '重新生成媒体变体', 'media', '/api/media/variants/generate', 'POST', 1, NULL, 0, '2026-11-15 20:36:53.663+08', 0, '2026-11-15 20:36:53.663+08'),
	(4, 'i18n:manage', '文案词条管理', 'i18n', '/api/i18n/save', 'POST', 1, NULL, 0, '2026-11-15 20:36:54.432004+08', 0, '2026-11-15 20:36:54.432004+08'),
	(5, 'seo:audit', '产物 SEO 体检', 'seo', '/api/seo/audit', 'POST', 1, NULL, 0, '2026-11-15 20:36:54.434937+08', 0, '2026-11-15 20:36:54.434937+08'),
	(6, 'i18n:view', '文案词条查看', 'i18n', '/api/i18n/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:54.69182+08', 0, '2026-11-15 20:36:54.69182+08'),
	(7, 'page:list', '页面列表', 'page', '/api/page/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(8, 'page:detail', '页面详情', 'page', '/api/page/detail', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(9, 'page:create', '新建页面', 'page', '/api/page/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(10, 'page:draft_save', '保存草稿', 'page', '/api/page/draft/save', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(11, 'page:revision_list', '修订记录', 'page', '/api/page/revision/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(12, 'page:build', '构建页面', 'page', '/api/page/build', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(13, 'page:publish', '发布页面', 'page', '/api/page/publish', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(14, 'page:rollback', '回滚页面', 'page', '/api/page/rollback', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(15, 'page:url_update', '更新页面URL', 'page', '/api/page/url/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(16, 'project:list', '项目列表', 'project', '/api/project/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(17, 'project:detail', '项目详情', 'project', '/api/project/detail', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(18, 'project:create', '新建项目', 'project', '/api/project/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(19, 'project:update', '更新项目', 'project', '/api/project/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(20, 'block:list', '区块列表', 'block', '/api/block/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(21, 'block:detail', '区块详情', 'block', '/api/block/detail', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(22, 'block:create', '新建区块', 'block', '/api/block/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(23, 'block:update', '更新区块', 'block', '/api/block/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(24, 'block:delete', '删除区块', 'block', '/api/block/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(25, 'media:list', '媒体列表', 'media', '/api/media/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(26, 'media:detail', '媒体详情', 'media', '/api/media/detail', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(27, 'media:upload', '上传媒体', 'media', '/api/media/upload', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(28, 'media:update', '更新媒体', 'media', '/api/media/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(29, 'media:delete', '删除媒体', 'media', '/api/media/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(30, 'media:category_tree', '媒体分类树', 'media', '/api/media/category/tree', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(31, 'media:category_create', '新建媒体分类', 'media', '/api/media/category/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(32, 'media:category_update', '更新媒体分类', 'media', '/api/media/category/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(33, 'media:category_delete', '删除媒体分类', 'media', '/api/media/category/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(34, 'artifact:detail', '构建产物详情', 'artifact', '/api/artifact/detail', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(35, 'publication:receipts_pending', '待处理发布回执', 'publication', '/api/publication/receipts/pending', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.150548+08', 0, '2026-11-15 20:36:55.150548+08'),
	(41, 'content:create', '内容创建', 'content', '/api/content/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.164694+08', 0, '2026-11-15 20:36:55.164694+08'),
	(42, 'content:update', '内容更新', 'content', '/api/content/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.164694+08', 0, '2026-11-15 20:36:55.164694+08'),
	(43, 'content:get', '内容详情', 'content', '/api/content/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.164694+08', 0, '2026-11-15 20:36:55.164694+08'),
	(44, 'content:list', '内容列表', 'content', '/api/content/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.164694+08', 0, '2026-11-15 20:36:55.164694+08'),
	(45, 'content:delete', '内容删除', 'content', '/api/content/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.164694+08', 0, '2026-11-15 20:36:55.164694+08'),
	(46, 'contenttemplate:create', '模板创建', 'contenttemplate', '/api/contenttemplate/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.165872+08', 0, '2026-11-15 20:36:55.165872+08'),
	(47, 'contenttemplate:update', '模板更新', 'contenttemplate', '/api/contenttemplate/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.165872+08', 0, '2026-11-15 20:36:55.165872+08'),
	(48, 'contenttemplate:get', '模板详情', 'contenttemplate', '/api/contenttemplate/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.165872+08', 0, '2026-11-15 20:36:55.165872+08'),
	(49, 'contenttemplate:list', '模板列表', 'contenttemplate', '/api/contenttemplate/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.165872+08', 0, '2026-11-15 20:36:55.165872+08'),
	(50, 'presentation:create', '实例创建', 'presentation', '/api/presentation/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.165872+08', 0, '2026-11-15 20:36:55.165872+08'),
	(51, 'presentation:rebuild', '实例重建', 'presentation', '/api/presentation/rebuild', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.165872+08', 0, '2026-11-15 20:36:55.165872+08'),
	(52, 'presentation:get', '实例详情', 'presentation', '/api/presentation/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.165872+08', 0, '2026-11-15 20:36:55.165872+08'),
	(53, 'presentation:list', '实例列表', 'presentation', '/api/presentation/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.165872+08', 0, '2026-11-15 20:36:55.165872+08'),
	(54, 'presentation:delete', '实例删除', 'presentation', '/api/presentation/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.165872+08', 0, '2026-11-15 20:36:55.165872+08'),
	(55, 'project:theme_list', '主题列表', 'project', '/api/theme/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.167179+08', 0, '2026-11-15 20:36:55.167179+08'),
	(57, 'project:theme_create', '新建主题', 'project', '/api/theme/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.167179+08', 0, '2026-11-15 20:36:55.167179+08'),
	(58, 'project:theme_update', '更新主题', 'project', '/api/theme/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.167179+08', 0, '2026-11-15 20:36:55.167179+08'),
	(60, 'project:theme_delete', '删除主题', 'project', '/api/theme/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.167179+08', 0, '2026-11-15 20:36:55.167179+08'),
	(61, 'blueprint:create', '模板创建', 'blueprint', '/api/blueprint/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.168859+08', 0, '2026-11-15 20:36:55.168859+08'),
	(62, 'blueprint:update', '模板更新', 'blueprint', '/api/blueprint/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.168859+08', 0, '2026-11-15 20:36:55.168859+08'),
	(63, 'blueprint:publish', '模板发布', 'blueprint', '/api/blueprint/publish', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.168859+08', 0, '2026-11-15 20:36:55.168859+08'),
	(64, 'blueprint:get', '模板详情', 'blueprint', '/api/blueprint/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.168859+08', 0, '2026-11-15 20:36:55.168859+08'),
	(65, 'blueprint:list', '模板列表', 'blueprint', '/api/blueprint/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.168859+08', 0, '2026-11-15 20:36:55.168859+08'),
	(66, 'blueprint:delete', '模板删除', 'blueprint', '/api/blueprint/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.168859+08', 0, '2026-11-15 20:36:55.168859+08'),
	(67, 'blueprint:init', '初始化页面', 'blueprint', '/api/blueprint/init', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.168859+08', 0, '2026-11-15 20:36:55.168859+08'),
	(68, 'navigation:create', '导航创建', 'navigation', '/api/navigation/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.168859+08', 0, '2026-11-15 20:36:55.168859+08'),
	(69, 'navigation:update', '导航更新', 'navigation', '/api/navigation/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.168859+08', 0, '2026-11-15 20:36:55.168859+08'),
	(70, 'navigation:get', '导航详情', 'navigation', '/api/navigation/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.168859+08', 0, '2026-11-15 20:36:55.168859+08'),
	(71, 'navigation:list', '导航列表', 'navigation', '/api/navigation/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.168859+08', 0, '2026-11-15 20:36:55.168859+08'),
	(72, 'navigation:delete', '导航删除', 'navigation', '/api/navigation/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.168859+08', 0, '2026-11-15 20:36:55.168859+08'),
	(73, 'admin:list', '管理员列表', 'admin', '/api/admin/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(74, 'admin:detail', '管理员详情', 'admin', '/api/admin/detail', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(75, 'admin:create', '新建管理员', 'admin', '/api/admin/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(76, 'admin:edit', '编辑管理员', 'admin', '/api/admin/edit', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(77, 'admin:delete', '删除管理员', 'admin', '/api/admin/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(78, 'admin:role_list', '管理员角色查看', 'admin', '/api/admin/role/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(79, 'admin:role_save', '管理员角色分配', 'admin', '/api/admin/role/save', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(80, 'admin:menu_list', '管理员菜单查看', 'admin', '/api/admin/menu/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(81, 'admin:menu_save', '管理员菜单分配', 'admin', '/api/admin/menu/save', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(82, 'role:list', '角色列表', 'role', '/api/role/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(83, 'role:detail', '角色详情', 'role', '/api/role/detail', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(84, 'role:create', '新建角色', 'role', '/api/role/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(85, 'role:update', '更新角色', 'role', '/api/role/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(86, 'role:delete', '删除角色', 'role', '/api/role/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(87, 'role:menu_list', '角色菜单查看', 'role', '/api/role/menu/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(88, 'role:menu_save', '角色菜单分配', 'role', '/api/role/menu/save', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(89, 'role:user_list', '角色用户查看', 'role', '/api/role/user/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(90, 'role:user_save', '角色用户分配', 'role', '/api/role/user/save', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(91, 'permission:list', '权限点列表', 'permission', '/api/permission/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(92, 'permission:detail', '权限点详情', 'permission', '/api/permission/detail', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(93, 'permission:options', '权限点选项', 'permission', '/api/permission/options', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(94, 'permission:create', '新建权限点', 'permission', '/api/permission/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(95, 'permission:update', '更新权限点', 'permission', '/api/permission/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(96, 'permission:delete', '删除权限点', 'permission', '/api/permission/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(97, 'menu:list', '菜单树', 'menu', '/api/menu/tree', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(98, 'menu:detail', '菜单详情', 'menu', '/api/menu/detail', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(99, 'menu:create', '新建菜单', 'menu', '/api/menu/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(100, 'menu:update', '更新菜单', 'menu', '/api/menu/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08') ON CONFLICT DO NOTHING;
INSERT INTO public.sys_permission VALUES
	(101, 'menu:delete', '删除菜单', 'menu', '/api/menu/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(109, 'datarule:list', '数据规则列表', 'datarule', '/api/datarule/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(110, 'datarule:detail', '数据规则详情', 'datarule', '/api/datarule/detail', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(111, 'datarule:create', '新建数据规则', 'datarule', '/api/datarule/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(112, 'datarule:update', '更新数据规则', 'datarule', '/api/datarule/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(113, 'datarule:delete', '删除数据规则', 'datarule', '/api/datarule/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(114, 'datarule:schema_list', '数据域清单', 'datarule', '/api/datarule/schema/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(115, 'datarule:schema_detail', '数据域详情', 'datarule', '/api/datarule/schema/detail', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(116, 'datarule:assignment_list', '规则分配查看', 'datarule', '/api/datarule/assignment/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(117, 'datarule:assignment_save', '规则分配保存', 'datarule', '/api/datarule/assignment/save', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.170364+08', 0, '2026-11-15 20:36:55.170364+08'),
	(118, 'media:references', '媒体引用来源', 'media', '/api/media/references', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.190529+08', 0, '2026-11-15 20:36:55.190529+08'),
	(119, 'media:replace', '媒体换图', 'media', '/api/media/replace', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.190529+08', 0, '2026-11-15 20:36:55.190529+08'),
	(120, 'page:publication_audit', '发布面巡检', 'page', '/api/page/publication/audit', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.191479+08', 0, '2026-11-15 20:36:55.191479+08'),
	(121, 'page:artifact_rebuild', '重建产物文件', 'page', '/api/page/artifact/rebuild', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.191479+08', 0, '2026-11-15 20:36:55.191479+08'),
	(122, 'page:artifact_gc', '回收产物文件', 'page', '/api/page/artifact/gc', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.192383+08', 0, '2026-11-15 20:36:55.192383+08'),
	(123, 'content:collections', '查看内容集合元数据', 'content', '/api/content/collections', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.193072+08', 0, '2026-11-15 20:36:55.193072+08'),
	(124, 'product:create', '商品创建', 'product', '/api/product/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.193627+08', 0, '2026-11-15 20:36:55.193627+08'),
	(125, 'product:update', '商品更新', 'product', '/api/product/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.193627+08', 0, '2026-11-15 20:36:55.193627+08'),
	(126, 'product:get', '商品详情', 'product', '/api/product/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.193627+08', 0, '2026-11-15 20:36:55.193627+08'),
	(127, 'product:list', '商品列表', 'product', '/api/product/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.193627+08', 0, '2026-11-15 20:36:55.193627+08'),
	(128, 'product:delete', '商品删除', 'product', '/api/product/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.193627+08', 0, '2026-11-15 20:36:55.193627+08'),
	(129, 'product:variant_create', '变体创建', 'product', '/api/product/variant/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.193627+08', 0, '2026-11-15 20:36:55.193627+08'),
	(130, 'product:variant_update', '变体更新', 'product', '/api/product/variant/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.193627+08', 0, '2026-11-15 20:36:55.193627+08'),
	(131, 'product:variant_delete', '变体删除', 'product', '/api/product/variant/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.193627+08', 0, '2026-11-15 20:36:55.193627+08'),
	(132, 'product:attribute_list', '属性组列表', 'product', '/api/product/attribute/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.197061+08', 0, '2026-11-15 20:36:55.197061+08'),
	(133, 'product:attribute_get', '属性组详情', 'product', '/api/product/attribute/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.197061+08', 0, '2026-11-15 20:36:55.197061+08'),
	(134, 'product:attribute_create', '属性组创建', 'product', '/api/product/attribute/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.197061+08', 0, '2026-11-15 20:36:55.197061+08'),
	(135, 'product:attribute_update', '属性组更新', 'product', '/api/product/attribute/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.197061+08', 0, '2026-11-15 20:36:55.197061+08'),
	(136, 'product:attribute_delete', '属性组删除', 'product', '/api/product/attribute/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.197061+08', 0, '2026-11-15 20:36:55.197061+08'),
	(137, 'product:attribute_set_values', '属性值保存', 'product', '/api/product/attribute/set-values', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.197061+08', 0, '2026-11-15 20:36:55.197061+08'),
	(138, 'product:variant_generate', '变体组合生成', 'product', '/api/product/variant/generate', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.199983+08', 0, '2026-11-15 20:36:55.199983+08'),
	(139, 'product:category_list', '商品分类列表', 'product', '/api/product/category/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.201007+08', 0, '2026-11-15 20:36:55.201007+08'),
	(140, 'product:category_get', '商品分类详情', 'product', '/api/product/category/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.201007+08', 0, '2026-11-15 20:36:55.201007+08'),
	(141, 'product:category_create', '商品分类创建', 'product', '/api/product/category/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.201007+08', 0, '2026-11-15 20:36:55.201007+08'),
	(142, 'product:category_update', '商品分类更新', 'product', '/api/product/category/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.201007+08', 0, '2026-11-15 20:36:55.201007+08'),
	(143, 'product:category_delete', '商品分类删除', 'product', '/api/product/category/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.201007+08', 0, '2026-11-15 20:36:55.201007+08'),
	(144, 'product:brand_list', '商品品牌列表', 'product', '/api/product/brand/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.201007+08', 0, '2026-11-15 20:36:55.201007+08'),
	(145, 'product:brand_get', '商品品牌详情', 'product', '/api/product/brand/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.201007+08', 0, '2026-11-15 20:36:55.201007+08'),
	(146, 'product:brand_create', '商品品牌创建', 'product', '/api/product/brand/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.201007+08', 0, '2026-11-15 20:36:55.201007+08'),
	(147, 'product:brand_update', '商品品牌更新', 'product', '/api/product/brand/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.201007+08', 0, '2026-11-15 20:36:55.201007+08'),
	(148, 'product:brand_delete', '商品品牌删除', 'product', '/api/product/brand/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.201007+08', 0, '2026-11-15 20:36:55.201007+08'),
	(149, 'product:tag_list', '商品标签列表', 'product', '/api/product/tag/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.203855+08', 0, '2026-11-15 20:36:55.203855+08'),
	(150, 'product:tag_get', '商品标签详情', 'product', '/api/product/tag/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.203855+08', 0, '2026-11-15 20:36:55.203855+08'),
	(151, 'product:tag_products', '商品标签命中商品', 'product', '/api/product/tag/products', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.203855+08', 0, '2026-11-15 20:36:55.203855+08'),
	(152, 'product:tag_rule_types', '商品标签规则类型', 'product', '/api/product/tag/rule-types', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.203855+08', 0, '2026-11-15 20:36:55.203855+08'),
	(153, 'product:tag_create', '商品标签创建', 'product', '/api/product/tag/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.203855+08', 0, '2026-11-15 20:36:55.203855+08'),
	(154, 'product:tag_update', '商品标签更新', 'product', '/api/product/tag/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.203855+08', 0, '2026-11-15 20:36:55.203855+08'),
	(155, 'product:tag_delete', '商品标签删除', 'product', '/api/product/tag/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.203855+08', 0, '2026-11-15 20:36:55.203855+08'),
	(156, 'product:tag_recalc', '商品标签重算', 'product', '/api/product/tag/recalc', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.203855+08', 0, '2026-11-15 20:36:55.203855+08'),
	(157, 'product:pricing_rules', '定价规则类型', 'product', '/api/product/pricing/rules', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.20926+08', 0, '2026-11-15 20:36:55.20926+08'),
	(158, 'product:pricing_roundings', '定价尾数处理', 'product', '/api/product/pricing/roundings', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.20926+08', 0, '2026-11-15 20:36:55.20926+08'),
	(159, 'product:pricing_preview', '定价试算预览', 'product', '/api/product/pricing/preview', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.20926+08', 0, '2026-11-15 20:36:55.20926+08'),
	(160, 'product:pricing_apply', '定价应用落库', 'product', '/api/product/pricing/apply', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.20926+08', 0, '2026-11-15 20:36:55.20926+08'),
	(161, 'product:pricing_history', '定价留痕列表', 'product', '/api/product/pricing/history', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.20926+08', 0, '2026-11-15 20:36:55.20926+08'),
	(162, 'product:pricing_adjustment', '定价留痕详情', 'product', '/api/product/pricing/adjustment', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.20926+08', 0, '2026-11-15 20:36:55.20926+08'),
	(163, 'presentation:preview', '实例预览', 'presentation', '/api/presentation/preview', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.21487+08', 0, '2026-11-15 20:36:55.21487+08'),
	(164, 'presentation:get_by_entity', '实例按实体查询', 'presentation', '/api/presentation/get-by-entity', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.21487+08', 0, '2026-11-15 20:36:55.21487+08'),
	(165, 'inventory:warehouse_list', '仓库列表', 'inventory', '/api/inventory/warehouse/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.21705+08', 0, '2026-11-15 20:36:55.21705+08'),
	(166, 'inventory:warehouse_get', '仓库详情', 'inventory', '/api/inventory/warehouse/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.21705+08', 0, '2026-11-15 20:36:55.21705+08'),
	(167, 'inventory:warehouse_create', '新建仓库', 'inventory', '/api/inventory/warehouse/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.21705+08', 0, '2026-11-15 20:36:55.21705+08'),
	(168, 'inventory:warehouse_update', '修改仓库', 'inventory', '/api/inventory/warehouse/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.21705+08', 0, '2026-11-15 20:36:55.21705+08'),
	(169, 'inventory:warehouse_delete', '删除仓库', 'inventory', '/api/inventory/warehouse/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.21705+08', 0, '2026-11-15 20:36:55.21705+08'),
	(170, 'inventory:stock_list', '库存记录列表', 'inventory', '/api/inventory/stock/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.21705+08', 0, '2026-11-15 20:36:55.21705+08'),
	(171, 'inventory:stock_sku', '某 SKU 各仓库存', 'inventory', '/api/inventory/stock/sku', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.21705+08', 0, '2026-11-15 20:36:55.21705+08'),
	(172, 'inventory:stock_get', '库存记录详情', 'inventory', '/api/inventory/stock/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.21705+08', 0, '2026-11-15 20:36:55.21705+08'),
	(173, 'inventory:stock_ensure', '库存记录生成', 'inventory', '/api/inventory/stock/ensure', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.21705+08', 0, '2026-11-15 20:36:55.21705+08'),
	(174, 'inventory:reason_create', '新建变动原因', 'inventory', '/api/inventory/reason/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.223904+08', 0, '2026-11-15 20:36:55.223904+08'),
	(175, 'inventory:reason_update', '修改变动原因', 'inventory', '/api/inventory/reason/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.223904+08', 0, '2026-11-15 20:36:55.223904+08'),
	(176, 'inventory:movement_list', '库存流水列表', 'inventory', '/api/inventory/movement/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.223904+08', 0, '2026-11-15 20:36:55.223904+08'),
	(177, 'inventory:stock_change', '按 SKU 增减库存', 'inventory', '/api/inventory/stock/change', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.223904+08', 0, '2026-11-15 20:36:55.223904+08'),
	(178, 'inventory:reason_list', '变动原因列表', 'inventory', '/api/inventory/reason/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.223904+08', 0, '2026-11-15 20:36:55.223904+08'),
	(179, 'inventory:stock_deduct', '按 SKU 扣减库存', 'inventory', '/api/inventory/stock/deduct', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.223904+08', 0, '2026-11-15 20:36:55.223904+08'),
	(180, 'inventory:source_list', '货源列表', 'inventory', '/api/inventory/source/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.225429+08', 0, '2026-11-15 20:36:55.225429+08'),
	(181, 'inventory:source_update', '修改货源', 'inventory', '/api/inventory/source/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.225429+08', 0, '2026-11-15 20:36:55.225429+08'),
	(182, 'inventory:source_create', '新建货源', 'inventory', '/api/inventory/source/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.225429+08', 0, '2026-11-15 20:36:55.225429+08'),
	(183, 'inventory:source_delete', '删除货源', 'inventory', '/api/inventory/source/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.225429+08', 0, '2026-11-15 20:36:55.225429+08'),
	(184, 'inventory:source_get', '货源详情', 'inventory', '/api/inventory/source/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.225429+08', 0, '2026-11-15 20:36:55.225429+08'),
	(185, 'inventory:source_summary', '货源关联方统计', 'inventory', '/api/inventory/source/summary', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.225429+08', 0, '2026-11-15 20:36:55.225429+08'),
	(186, 'inventory:purchase_create', '新建采购单', 'inventory', '/api/inventory/purchase/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.22895+08', 0, '2026-11-15 20:36:55.22895+08'),
	(187, 'inventory:purchase_history', '进货历史', 'inventory', '/api/inventory/purchase/history', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.22895+08', 0, '2026-11-15 20:36:55.22895+08'),
	(188, 'inventory:purchase_get', '采购单详情', 'inventory', '/api/inventory/purchase/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.22895+08', 0, '2026-11-15 20:36:55.22895+08'),
	(189, 'inventory:purchase_receipt', '采购收货入库', 'inventory', '/api/inventory/purchase/receipt', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.22895+08', 0, '2026-11-15 20:36:55.22895+08'),
	(190, 'inventory:purchase_update', '修改采购单', 'inventory', '/api/inventory/purchase/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.22895+08', 0, '2026-11-15 20:36:55.22895+08'),
	(191, 'inventory:purchase_list', '采购单列表', 'inventory', '/api/inventory/purchase/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.22895+08', 0, '2026-11-15 20:36:55.22895+08'),
	(192, 'inventory:purchase_production', '生产入库', 'inventory', '/api/inventory/purchase/production', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.22895+08', 0, '2026-11-15 20:36:55.22895+08'),
	(193, 'masterdata:change_entity', '单实体变更历史', 'masterdata', '/api/masterdata/change/entity', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.236858+08', 0, '2026-11-15 20:36:55.236858+08'),
	(194, 'masterdata:change_entities', '实体变更历史清单', 'masterdata', '/api/masterdata/change/entities', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.236858+08', 0, '2026-11-15 20:36:55.236858+08'),
	(195, 'masterdata:change_count', '变更记录计数', 'masterdata', '/api/masterdata/change/count', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.236858+08', 0, '2026-11-15 20:36:55.236858+08'),
	(196, 'masterdata:change_list', '变更记录列表', 'masterdata', '/api/masterdata/change/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.236858+08', 0, '2026-11-15 20:36:55.236858+08'),
	(197, 'mail:account_list', '发信账号列表', 'mail', '/api/mail/account/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.2406+08', 0, '2026-11-15 20:36:55.2406+08'),
	(198, 'mail:account_save', '保存发信账号', 'mail', '/api/mail/account/save', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.2406+08', 0, '2026-11-15 20:36:55.2406+08'),
	(199, 'mail:account_delete', '删除发信账号', 'mail', '/api/mail/account/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.2406+08', 0, '2026-11-15 20:36:55.2406+08'),
	(200, 'mail:account_default', '设默认发信账号', 'mail', '/api/mail/account/default', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.2406+08', 0, '2026-11-15 20:36:55.2406+08') ON CONFLICT DO NOTHING;
INSERT INTO public.sys_permission VALUES
	(201, 'mail:account_test', '测试发送邮件', 'mail', '/api/mail/account/test', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.2406+08', 0, '2026-11-15 20:36:55.2406+08'),
	(202, 'mail:template_list', '邮件模板列表', 'mail', '/api/mail/template/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.2406+08', 0, '2026-11-15 20:36:55.2406+08'),
	(203, 'mail:template_save', '保存邮件模板', 'mail', '/api/mail/template/save', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.2406+08', 0, '2026-11-15 20:36:55.2406+08'),
	(204, 'mail:template_delete', '删除邮件模板', 'mail', '/api/mail/template/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.2406+08', 0, '2026-11-15 20:36:55.2406+08'),
	(205, 'mail:contact_list', '联系人列表', 'mail', '/api/mail/contact/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.2406+08', 0, '2026-11-15 20:36:55.2406+08'),
	(206, 'mail:contact_import', '导入联系人', 'mail', '/api/mail/contact/import', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.2406+08', 0, '2026-11-15 20:36:55.2406+08'),
	(207, 'mail:contact_status', '修改联系人状态', 'mail', '/api/mail/contact/status', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.2406+08', 0, '2026-11-15 20:36:55.2406+08'),
	(208, 'mail:campaign_delete', '删除群发活动', 'mail', '/api/mail/campaign/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.244177+08', 0, '2026-11-15 20:36:55.244177+08'),
	(209, 'mail:campaign_get', '群发活动详情', 'mail', '/api/mail/campaign/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.244177+08', 0, '2026-11-15 20:36:55.244177+08'),
	(210, 'mail:campaign_start', '启动群发活动', 'mail', '/api/mail/campaign/start', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.244177+08', 0, '2026-11-15 20:36:55.244177+08'),
	(211, 'mail:campaign_save', '保存群发活动', 'mail', '/api/mail/campaign/save', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.244177+08', 0, '2026-11-15 20:36:55.244177+08'),
	(212, 'mail:campaign_list', '群发活动列表', 'mail', '/api/mail/campaign/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.244177+08', 0, '2026-11-15 20:36:55.244177+08'),
	(213, 'mail:automation_list', '自动化流程列表', 'mail', '/api/mail/automation/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.248878+08', 0, '2026-11-15 20:36:55.248878+08'),
	(214, 'mail:automation_get', '自动化流程详情', 'mail', '/api/mail/automation/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.248878+08', 0, '2026-11-15 20:36:55.248878+08'),
	(215, 'mail:automation_save', '保存自动化流程', 'mail', '/api/mail/automation/save', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.248878+08', 0, '2026-11-15 20:36:55.248878+08'),
	(216, 'mail:automation_status', '启停自动化流程', 'mail', '/api/mail/automation/status', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.248878+08', 0, '2026-11-15 20:36:55.248878+08'),
	(217, 'mail:automation_delete', '删除自动化流程', 'mail', '/api/mail/automation/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.248878+08', 0, '2026-11-15 20:36:55.248878+08'),
	(218, 'mail:automation_start', '把联系人加入流程', 'mail', '/api/mail/automation/start', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.248878+08', 0, '2026-11-15 20:36:55.248878+08'),
	(219, 'mail:automation_run_list', '自动化实例列表', 'mail', '/api/mail/automation/run/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.248878+08', 0, '2026-11-15 20:36:55.248878+08'),
	(220, 'mail:automation_run_detail', '自动化实例排障详情', 'mail', '/api/mail/automation/run/detail', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.248878+08', 0, '2026-11-15 20:36:55.248878+08'),
	(221, 'mail:automation_tick', '补投延时实例', 'mail', '/api/mail/automation/tick', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.248878+08', 0, '2026-11-15 20:36:55.248878+08'),
	(222, 'mail:automation_layout', '保存画布位置', 'mail', '/api/mail/automation/layout', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.251869+08', 0, '2026-11-15 20:36:55.251869+08'),
	(223, 'order:log_list', '状态流转流水', 'order', '/api/order/log/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.255563+08', 0, '2026-11-15 20:36:55.255563+08'),
	(224, 'order:item_list', '订单项列表', 'order', '/api/order/item/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.255563+08', 0, '2026-11-15 20:36:55.255563+08'),
	(225, 'order:status', '订单状态流转', 'order', '/api/order/status', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.255563+08', 0, '2026-11-15 20:36:55.255563+08'),
	(226, 'order:cancel', '取消订单', 'order', '/api/order/cancel', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.255563+08', 0, '2026-11-15 20:36:55.255563+08'),
	(227, 'order:get', '订单详情', 'order', '/api/order/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.255563+08', 0, '2026-11-15 20:36:55.255563+08'),
	(228, 'order:list', '订单列表', 'order', '/admin/orders', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.255563+08', 0, '2026-11-15 20:36:55.255563+08'),
	(229, 'order:refund', '订单退款', 'order', '/api/order/refund', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.255563+08', 0, '2026-11-15 20:36:55.255563+08'),
	(230, 'order:create', '新建订单', 'order', '/api/order/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.255563+08', 0, '2026-11-15 20:36:55.255563+08'),
	(234, 'order:coupon_update', '修改优惠码', 'order', '/api/order/coupon/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.267573+08', 0, '2026-11-15 20:36:55.267573+08'),
	(235, 'order:coupon_list', '优惠码列表', 'order', '/api/order/coupon/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.267573+08', 0, '2026-11-15 20:36:55.267573+08'),
	(236, 'order:coupon_get', '优惠码详情', 'order', '/api/order/coupon/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.267573+08', 0, '2026-11-15 20:36:55.267573+08'),
	(237, 'order:coupon_delete', '删除优惠码', 'order', '/api/order/coupon/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.267573+08', 0, '2026-11-15 20:36:55.267573+08'),
	(238, 'order:coupon_validate', '优惠码试算', 'order', '/api/order/coupon/validate', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.267573+08', 0, '2026-11-15 20:36:55.267573+08'),
	(239, 'order:coupon_redemption', '优惠码核销记录', 'order', '/api/order/coupon/redemption/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.267573+08', 0, '2026-11-15 20:36:55.267573+08'),
	(240, 'order:coupon_create', '新建优惠码', 'order', '/api/order/coupon/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.267573+08', 0, '2026-11-15 20:36:55.267573+08'),
	(241, 'order:return_approve', '同意退货', 'order', '/api/order/return/approve', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.273926+08', 0, '2026-11-15 20:36:55.273926+08'),
	(242, 'order:return_reject', '拒绝退货', 'order', '/api/order/return/reject', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.273926+08', 0, '2026-11-15 20:36:55.273926+08'),
	(243, 'order:return_list', '退货申请列表', 'order', '/api/order/return/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.273926+08', 0, '2026-11-15 20:36:55.273926+08'),
	(244, 'order:return_receive', '退货入库', 'order', '/api/order/return/receive', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.273926+08', 0, '2026-11-15 20:36:55.273926+08'),
	(245, 'order:return_get', '退货申请详情', 'order', '/api/order/return/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.273926+08', 0, '2026-11-15 20:36:55.273926+08'),
	(246, 'order:note', '订单备注', 'order', '/api/order/note', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.277105+08', 0, '2026-11-15 20:36:55.277105+08'),
	(247, 'analytics:view', '访问统计查看', 'analytics', '/api/analytics/summary', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.279065+08', 0, '2026-11-15 20:36:55.279065+08'),
	(248, 'page:delete', '删除页面', 'page', '/api/page/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.28521+08', 0, '2026-11-15 20:36:55.28521+08'),
	(249, 'block:clone', '克隆区块', 'block', '/api/block/clone', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.28521+08', 0, '2026-11-15 20:36:55.28521+08'),
	(250, 'user:customer_list', '查看客户列表', 'user', '/api/customer/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.290431+08', 0, '2026-11-15 20:36:55.290431+08'),
	(251, 'user:customer_detail', '查看客户详情', 'user', '/api/customer/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.290431+08', 0, '2026-11-15 20:36:55.290431+08'),
	(252, 'user:customer_status', '停用/启用客户账号', 'user', '/api/customer/status', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.290431+08', 0, '2026-11-15 20:36:55.290431+08'),
	(253, 'user:customer_unlock', '解除客户账号锁定', 'user', '/api/customer/unlock', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.290431+08', 0, '2026-11-15 20:36:55.290431+08'),
	(254, 'presentation:update_url', '详情页改 URL', 'presentation', '/api/presentation/update-url', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.29618+08', 0, '2026-11-15 20:36:55.29618+08'),
	(255, 'webhook:endpoint_save', '保存集成端点', 'webhook', '/api/webhook/endpoint/save', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.512798+08', 0, '2026-11-15 20:36:55.512798+08'),
	(256, 'webhook:endpoint_list', '集成端点列表', 'webhook', '/api/webhook/endpoint/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.512798+08', 0, '2026-11-15 20:36:55.512798+08'),
	(257, 'webhook:endpoint_delete', '删除集成端点', 'webhook', '/api/webhook/endpoint/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.512798+08', 0, '2026-11-15 20:36:55.512798+08'),
	(258, 'webhook:delivery_list', '投递日志', 'webhook', '/api/webhook/delivery/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.512798+08', 0, '2026-11-15 20:36:55.512798+08'),
	(259, 'webhook:delivery_retry', '重投投递', 'webhook', '/api/webhook/delivery/retry', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.512798+08', 0, '2026-11-15 20:36:55.512798+08'),
	(260, 'webhook:endpoint_status', '启停集成端点', 'webhook', '/api/webhook/endpoint/status', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.512798+08', 0, '2026-11-15 20:36:55.512798+08'),
	(261, 'build:jobs', '构建任务列表', 'build', '/api/build/jobs', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.514816+08', 0, '2026-11-15 20:36:55.514816+08'),
	(262, 'publication:seo_audit', 'SEO 审计', 'publication', '/api/publication/seo-audit', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.514816+08', 0, '2026-11-15 20:36:55.514816+08'),
	(263, 'build:queue', '构建队列状态', 'build', '/api/build/queue', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.514816+08', 0, '2026-11-15 20:36:55.514816+08'),
	(264, 'order:coupon_count_audit', '券计数对账', 'order', '/api/order/coupon/count-audit', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.514816+08', 0, '2026-11-15 20:36:55.514816+08'),
	(265, 'build:retry', '重试构建', 'build', '/api/build/retry', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.514816+08', 0, '2026-11-15 20:36:55.514816+08'),
	(266, 'page:redirect_view', '重定向列表', 'page', '/api/page/redirect', 'GET', 1, NULL, 0, '2026-11-15 20:36:55.520069+08', 0, '2026-11-15 20:36:55.520069+08'),
	(267, 'page:redirect_create', '新增重定向', 'page', '/api/page/redirect/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.520069+08', 0, '2026-11-15 20:36:55.520069+08'),
	(268, 'page:redirect_merge', '合并重定向链', 'page', '/api/page/redirect/merge', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.520069+08', 0, '2026-11-15 20:36:55.520069+08'),
	(269, 'page:redirect_delete', '删除重定向', 'page', '/api/page/redirect/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.520069+08', 0, '2026-11-15 20:36:55.520069+08'),
	(270, 'contenttemplate:delete', '模板删除', 'contenttemplate', '/api/contenttemplate/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.58095+08', 0, '2026-11-15 20:36:55.58095+08'),
	(271, 'contenttemplate:activate', '模板切换生效', 'contenttemplate', '/api/contenttemplate/activate', 'POST', 1, NULL, 0, '2026-11-15 20:36:55.652402+08', 0, '2026-11-15 20:36:55.652402+08'),
	(272, 'mail:contact_delete', '删除联系人', 'mail', '/api/mail/contact/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.018249+08', 0, '2026-11-15 20:36:56.018249+08'),
	(273, 'mail:contact_tag', '批量打标签', 'mail', '/api/mail/contact/tag', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.018249+08', 0, '2026-11-15 20:36:56.018249+08'),
	(274, 'mail:contact_save', '保存联系人', 'mail', '/api/mail/contact/save', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.018249+08', 0, '2026-11-15 20:36:56.018249+08'),
	(275, 'block:bulk_delete', '批量删除区块', 'block', '/api/block/bulk-delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.138605+08', 0, '2026-11-15 20:36:56.138605+08'),
	(277, 'navigation:sourceAdd', '来源加入导航', 'navigation', '/api/navigation/sources', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.647819+08', 0, '2026-11-15 20:36:56.647819+08'),
	(278, 'navigation:move', '导航排序', 'navigation', '/api/navigation/move', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.647819+08', 0, '2026-11-15 20:36:56.647819+08'),
	(279, 'navigation:deleteBulk', '导航批量删除', 'navigation', '/api/navigation/delete-bulk', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.647819+08', 0, '2026-11-15 20:36:56.647819+08'),
	(289, 'ai:chat', '对话入口', 'ai', '/api/ai/chat', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(290, 'ai:provider_delete', '删除供应商', 'ai', '/api/ai/provider/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(291, 'ai:provider_get', '供应商详情', 'ai', '/api/ai/provider/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(292, 'ai:provider_list', '供应商列表', 'ai', '/api/ai/provider/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(293, 'ai:provider_models_append', '追加模型到目录', 'ai', '/api/ai/provider/models/append', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(294, 'ai:provider_models_candidates', '模型候选清单', 'ai', '/api/ai/provider/models/candidates', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(295, 'ai:provider_models_fetch', '拉取可用模型', 'ai', '/api/ai/provider/models/fetch', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(296, 'ai:provider_models_list', '供应商可用模型列表', 'ai', '/api/ai/provider/models/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(297, 'ai:provider_models_restore', '恢复默认模型', 'ai', '/api/ai/provider/models/restore', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(298, 'ai:provider_models_save', '保存模型目录', 'ai', '/api/ai/provider/models/save', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(299, 'ai:provider_save', '保存供应商', 'ai', '/api/ai/provider/save', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(300, 'ai:provider_status', '启停供应商', 'ai', '/api/ai/provider/status', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(301, 'ai:session_append', '追加会话事件', 'ai', '/api/ai/session/append', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(302, 'ai:session_archive', '归档会话', 'ai', '/api/ai/session/archive', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(303, 'ai:session_events', '会话事件日志', 'ai', '/api/ai/session/events', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(304, 'ai:session_fold', '折叠会话', 'ai', '/api/ai/session/fold', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(305, 'ai:session_fold_plan', '会话折叠建议', 'ai', '/api/ai/session/fold/plan', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(306, 'ai:session_get', '会话详情', 'ai', '/api/ai/session/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(307, 'ai:session_list', '会话列表', 'ai', '/api/ai/session/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(308, 'ai:session_rename', '重命名会话', 'ai', '/api/ai/session/rename', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(309, 'ai:session_send', '向指定会话发消息', 'ai', '/api/ai/session/send', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(310, 'ai:token_create', '外部访问令牌签发', 'ai', '/api/ai/token/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(311, 'ai:token_list', '外部访问令牌查看', 'ai', '/api/ai/token/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(312, 'ai:token_revoke', '外部访问令牌撤销', 'ai', '/api/ai/token/revoke', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08') ON CONFLICT DO NOTHING;
INSERT INTO public.sys_permission VALUES
	(333, 'comment:list', '评论审核列表', 'comment', '/api/comment/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(334, 'comment:review', '评论批量审核', 'comment', '/api/comment/review', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(382, 'inventory:stock_alert', '库存预警', 'inventory', '/api/inventory/stock/alert', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(389, 'inventory:transfer_approve', '同意调拨', 'inventory', '/api/inventory/transfer/approve', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(390, 'inventory:transfer_cancel', '取消调拨', 'inventory', '/api/inventory/transfer/cancel', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(391, 'inventory:transfer_create', '建调拨单', 'inventory', '/api/inventory/transfer/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(392, 'inventory:transfer_get', '调拨单详情', 'inventory', '/api/inventory/transfer/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(393, 'inventory:transfer_list', '调拨单列表', 'inventory', '/api/inventory/transfer/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(394, 'inventory:transfer_options', '调拨候选货品', 'inventory', '/api/inventory/transfer/stock-options', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(395, 'inventory:transfer_receive', '调拨签收', 'inventory', '/api/inventory/transfer/receive', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(396, 'inventory:transfer_reject', '驳回调拨', 'inventory', '/api/inventory/transfer/reject', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(397, 'inventory:transfer_ship', '调拨出货', 'inventory', '/api/inventory/transfer/ship', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(450, 'membership:assign_list', '会员归属列表', 'membership', '/api/membership/assign/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(451, 'membership:assign_set', '手工指定会员等级', 'membership', '/api/membership/assign/set', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(452, 'membership:assign_unlock', '取消手工锁定', 'membership', '/api/membership/assign/unlock', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(453, 'membership:entitlement_save', '保存等级权益', 'membership', '/api/membership/entitlement/save', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(454, 'membership:recalc', '重算会员归属', 'membership', '/api/membership/recalc', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(455, 'membership:resolve', '解析会员身份', 'membership', '/api/membership/resolve', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(456, 'membership:tier_create', '新建等级', 'membership', '/api/membership/tier/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(457, 'membership:tier_delete', '删除等级', 'membership', '/api/membership/tier/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(458, 'membership:tier_get', '等级详情', 'membership', '/api/membership/tier/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(459, 'membership:tier_list', '等级列表', 'membership', '/api/membership/tier/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(460, 'membership:tier_update', '更新等级', 'membership', '/api/membership/tier/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(476, 'order:carrier_create', '新建承运商', 'order', '/api/order/carrier/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(477, 'order:carrier_list', '承运商列表', 'order', '/api/order/carrier/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(478, 'order:carrier_manage', '承运商配置', 'order', '/api/order/carrier/update', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(488, 'order:currency_rate_get', '读汇率', 'order', '/api/order/currency/rate', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(489, 'order:currency_rate_set', '写汇率', 'order', '/api/order/currency/rate', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(496, 'order:pending_ship', '待发货', 'order', '/api/order/shipment/pending', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(503, 'order:ship', '订单发货', 'order', '/api/order/shipment/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(504, 'order:ship_form', '发货表单', 'order', '/api/order/shipment/form', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(505, 'order:shipment_list', '发货单列表', 'order', '/api/order/shipment/list', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(523, 'page:seo_patrol', 'SEO 合规巡检', 'page', '/api/page/seo/patrol', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(545, 'product:attribute_bulk_delete', '属性组批量删除', 'product', '/api/product/attribute/bulk-delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(552, 'product:brand_bulk_delete', '商品品牌批量删除', 'product', '/api/product/brand/bulk-delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(557, 'product:brand_seo_score', '商品品牌 SEO 评分', 'product', '/api/product/brand/seo-score', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(559, 'product:bulk_delete', '商品批量删除', 'product', '/api/product/bulk-delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(560, 'product:bulk_pricing', '批量改价', 'product', '/api/product/bulk-pricing', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(561, 'product:category_bulk_delete', '商品分类批量删除', 'product', '/api/product/category/bulk-delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(566, 'product:category_parents', '商品父分类候选', 'product', '/api/product/category/parents', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(567, 'product:category_seo_score', '商品分类 SEO 评分', 'product', '/api/product/category/seo-score', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(571, 'product:detail_template_apply', '商品详情模板切换', 'product', '/api/product/detail-template/apply', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(572, 'product:detail_template_create', '商品详情模板新建', 'product', '/api/product/detail-template/create', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(573, 'product:detail_template_publish', '商品详情模板发布', 'product', '/api/product/detail-template/publish', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(574, 'product:detail_template_reapply', '详情页模板套用预设', 'product', '/api/product/detail-template/reapply-preset', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(575, 'product:detail_template_rollback', '详情页模板回滚快照', 'product', '/api/product/detail-template/rollback-document', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(576, 'product:detail_template_update_url', '商品详情模板改 URL', 'product', '/api/product/detail-template/update-url', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(585, 'product:publish_attempts', '商品发布历史', 'product', '/api/product/publish-attempts', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(586, 'product:rating_add', '商品评分新增', 'product', '/api/product/rating/add', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(587, 'product:rating_delete', '商品评分删除', 'product', '/api/product/rating/delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(588, 'product:seo_score', '商品 SEO 评分', 'product', '/api/product/seo-score', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(589, 'product:tag_bulk_delete', '商品标签批量删除', 'product', '/api/product/tag/bulk-delete', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(603, 'product:variant_preview', '商品变体组合预览', 'product', '/api/product/variant/preview', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(604, 'product:variant_save', '变体清单保存', 'product', '/api/product/variant/save', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(628, 'sysconfig:get', '读取系统设置', 'sysconfig', '/api/sysconfig/get', 'GET', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(629, 'sysconfig:save', '保存系统设置', 'sysconfig', '/api/sysconfig/save', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(630, 'sysconfig:system_save', '原子保存系统默认设置', 'sysconfig', '/api/sysconfig/system/save', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(631, 'user:customer_bulk_status', '批量停用/启用客户账号', 'user', '/api/customer/bulk-status', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(632, 'user:customer_bulk_unlock', '批量解除客户账号锁定', 'user', '/api/customer/bulk-unlock', 'POST', 1, NULL, 0, '2026-11-15 20:36:56.651068+08', 0, '2026-11-15 20:36:56.651068+08'),
	(643, 'ai:toolcall_list', '工具调用审计查看', 'ai', '/api/ai/toolcall/list', 'GET', 1, '审计流水含参数/结果摘要，单独成点，不借 token_list', 0, '2026-11-16 11:00:00.000000+08', 0, '2026-11-16 11:00:00.000000+08') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(644, 'page:form_inbox', '查看表单收件', 'page', '/admin/pages/form-inbox', 'GET', 1, '收件含访客填写的联系信息，独立于页面列表授权', 0, '2026-11-20 00:00:00+00', 0, '2026-11-20 00:00:00+00') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(645, 'admin:my_profile', '查看我的资料', 'admin', '/admin/my/profile', 'GET', 1, '本人资料自助页，不与其他管理员数据混用', 0, '2026-11-20 00:00:00+00', 0, '2026-11-20 00:00:00+00'),
	(647, 'ai:my_audit', '查看我的工具调用', 'ai', '/admin/my/ai-audit', 'GET', 1, '本人工具调用流水，不显示他人记录', 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00'),
	(648, 'ai:my_sessions', '查看我的 AI 会话', 'ai', '/admin/my/ai-sessions', 'GET', 1, '本人 AI 会话，服务端固定创建人', 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00'),
	(650, 'order:assign', '分配订单', 'order', '/admin/orders/assign', 'POST', 1, '把订单分配给管理员或角色，只影响「我的订单」视图', 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00'),
	(652, 'product:assign', '分配商品', 'product', '/admin/products/assign', 'POST', 1, '把商品分配给管理员或角色，只影响「我的商品」视图', 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00'),
	(654, 'order:coupon_assign', '分配优惠码', 'order', '/admin/coupons/assign', 'POST', 1, '把优惠码分配给管理员或角色，只影响「我的优惠码」视图', 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00'),
	(656, 'inventory:purchase_assign', '分配采购单', 'inventory', '/admin/inventory/purchases/assign', 'POST', 1, '把采购单分配给管理员或角色，只影响「我的采购」视图', 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00'),
	(658, 'contenttemplate:assign', '分配内容模板', 'contenttemplate', '/admin/content-templates/assign', 'POST', 1, '把内容模板分配给管理员或角色，只影响「我的内容模板」视图', 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00'),
	(660, 'mail:campaign_assign', '分配邮件活动', 'mail', '/admin/mail-campaigns/assign', 'POST', 1, '把邮件活动分配给管理员或角色，只影响「我的邮件活动」视图', 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00'),
	(661, 'mail:my_campaigns', '我的邮件活动', 'mail', '/admin/my/mail-campaigns', 'GET', 1, '只看分配给我或我的角色的邮件活动', 0, '2026-11-21 00:00:00+00', 0, '2026-11-21 00:00:00+00') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(662, 'admin:my_password', '修改密码', 'admin', '/admin/my/password', 'GET', 1, '本人自助改密页；只改当前登录人的密码', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00'),
	(663, 'admin:my_password_update', '保存新密码', 'admin', '/admin/my/password/update', 'POST', 1, '本人自助改密提交；校验旧密码后更新', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(664, 'traffic:sync', '同步流量数据', 'traffic', '/admin/traffic/sync', 'POST', 1, '手动触发 GSC/GA4 采集；凭据与工程绑定来自系统配置和站点设置', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(665, 'traffic:index_import', '导入收录快照', 'traffic', '/admin/traffic/index/snapshots', 'POST', 1, '导入 Page Indexing 快照与 URL 证据；守恒关系由服务校验', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00'),
	(666, 'traffic:sitemap_sync', '同步 Sitemap', 'traffic', '/admin/traffic/index/sitemap/sync', 'POST', 1, '抓取 Sitemap 或 Sitemap 索引并覆盖 URL 列表', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00'),
	(667, 'traffic:crawl', '发起站点抓取', 'traffic', '/admin/traffic/index/crawl', 'POST', 1, '发起受限抓取；目标经 SSRF 校验并遵守 robots', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00'),
	(668, 'traffic:crawl_cancel', '取消站点抓取', 'traffic', '/admin/traffic/index/crawl/cancel', 'POST', 1, '取消排队或运行中的抓取批次', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(669, 'traffic:report_run', '运行 SEO 报告', 'traffic', '/admin/traffic/reports/run', 'POST', 1, '运行报告目录中的单个报告；报告按工程与采集批次隔离', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00'),
	(670, 'traffic:report_cancel', '取消 SEO 报告', 'traffic', '/admin/traffic/report-runs/cancel', 'POST', 1, '取消排队或运行中的报告批次', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(671, 'ai:task_view', '查看报告任务', 'ai', '/admin/ai/tasks', 'GET', 1, '查看任务与审批状态；只读', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00'),
	(672, 'ai:task_manage', '创建报告任务', 'ai', '/admin/ai/tasks/from-report', 'POST', 1, '把报告 findings 转为待审批任务；幂等', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00'),
	(673, 'ai:task_done', '完成任务', 'ai', '/admin/ai/tasks/done', 'POST', 1, '把已通过任务标记完成', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00'),
	(674, 'ai:review', '查看任务审核', 'ai', '/admin/ai/review', 'GET', 1, '查看待审核任务', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00'),
	(675, 'ai:review_verdict', '审批任务', 'ai', '/admin/ai/review/verdict', 'POST', 1, '通过或打回待审核任务，写入审批流水', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(676, 'traffic:keywords', '查看关键词与机会', 'traffic', '/admin/traffic/keywords', 'GET', 1, '查看 DataForSEO 研究页与历史结果', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00'),
	(677, 'traffic:keywords_run', '拉取关键词研究', 'traffic', '/admin/traffic/keywords/run', 'POST', 1, '直接调用 DataForSEO 只读接口并落库结果；费用按提供方返回记录', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(678, 'kb:read', '查看知识库', 'knowledge', '/admin/knowledge', 'GET', 1, '查看文档、版本与检索结果', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00'),
	(679, 'kb:write', '导入知识文档', 'knowledge', '/admin/knowledge/documents/save', 'POST', 1, '导入或追加文档版本并生成分块', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00'),
	(680, 'kb:delete', '删除知识文档', 'knowledge', '/admin/knowledge/documents/delete', 'POST', 1, '软删除文档；检索立即不可见', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(681, 'ai:skill_read', '查看 Skills', 'ai', '/admin/ai/skills', 'GET', 1, '查看技能目录与运行记录', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00'),
	(682, 'ai:skill_manage', '启停 Skills', 'ai', '/admin/ai/skills/toggle', 'POST', 1, '按工程启用或停用技能', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00'),
	(683, 'ai:skill_run', '运行 Skills', 'ai', '/admin/ai/skills/run', 'POST', 1, '运行内置原生技能并写运行快照', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(684, 'kb:embedding_manage', '管理知识向量空间', 'knowledge', '/admin/knowledge/spaces/save', 'POST', 1, '创建/更新向量空间；换模型会清空旧向量', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00'),
	(685, 'kb:embedding_build', '构建知识向量', 'knowledge', '/admin/knowledge/spaces/build', 'POST', 1, '调用 embedding 供应商并重建 HNSW 向量', 0, '2026-11-23 00:00:00+00', 0, '2026-11-23 00:00:00+00') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(686, 'ai:job_create', '创建 AI 任务', 'ai', '/admin/ai/tasks/create', 'POST', 1, '创建只读分析任务与角色链', 0, '2026-11-24 00:00:00+00', 0, '2026-11-24 00:00:00+00'),
	(687, 'ai:job_control', '控制 AI 任务', 'ai', '/admin/ai/tasks/control', 'POST', 1, '开始、暂停、恢复或取消任务；暂停后停止领取新节点', 0, '2026-11-24 00:00:00+00', 0, '2026-11-24 00:00:00+00'),
	(688, 'ai:job_budget', '管理任务预算', 'ai', '/admin/ai/tasks/budget', 'POST', 1, '设置工程币种预算上限；预留和结算由服务端原子执行', 0, '2026-11-24 00:00:00+00', 0, '2026-11-24 00:00:00+00'),
	(689, 'ai:review_approval', '审批写动作', 'ai', '/admin/ai/review/approval', 'POST', 1, '通过或拒绝写动作审批；绑定操作、对象与参数哈希', 0, '2026-11-24 00:00:00+00', 0, '2026-11-24 00:00:00+00') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(690, 'admin:my_profile_update', '保存我的资料', 'admin', '/admin/my/profile/update', 'POST', 1, '只更新本人姓名/邮箱/手机/头像', 0, '2026-11-29 00:00:00+00', 0, '2026-11-29 00:00:00+00'),
	(691, 'ai:my_tokens', '查看我的访问令牌', 'ai', '/admin/my/ai-tokens', 'GET', 1, '本人访问令牌，不显示他人令牌', 0, '2026-11-29 00:00:00+00', 0, '2026-11-29 00:00:00+00'),
	(692, 'order:my_list', '我的订单', 'order', '/admin/my/orders', 'GET', 1, '只看分配给我或我的角色的订单', 0, '2026-11-29 00:00:00+00', 0, '2026-11-29 00:00:00+00'),
	(693, 'product:my_list', '我的商品', 'product', '/admin/my/products', 'GET', 1, '只看分配给我或我的角色的商品', 0, '2026-11-29 00:00:00+00', 0, '2026-11-29 00:00:00+00'),
	(694, 'order:my_coupons', '我的优惠码', 'order', '/admin/my/coupons', 'GET', 1, '只看分配给我或我的角色的优惠码', 0, '2026-11-29 00:00:00+00', 0, '2026-11-29 00:00:00+00'),
	(695, 'inventory:my_purchases', '我的采购', 'inventory', '/admin/my/purchases', 'GET', 1, '只看分配给我或我的角色的采购单', 0, '2026-11-29 00:00:00+00', 0, '2026-11-29 00:00:00+00'),
	(696, 'contenttemplate:my_list', '我的内容模板', 'contenttemplate', '/admin/my/content-templates', 'GET', 1, '只看分配给我或我的角色的内容模板', 0, '2026-11-29 00:00:00+00', 0, '2026-11-29 00:00:00+00') ON CONFLICT DO NOTHING;


INSERT INTO public.sys_permission VALUES
	(697, 'fx:settings_view', '查看币种与汇率设置', 'fx', '/api/fx/settings/get', 'GET', 1, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00'),
	(698, 'fx:settings_save', '修改币种与汇率设置', 'fx', '/api/fx/settings/save', 'POST', 1, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00'),
	(699, 'fx:rate_add', '手工新增汇率', 'fx', '/api/fx/rate/add', 'POST', 1, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00'),
	(700, 'fx:pending_resolve', '确认或忽略待确认汇率', 'fx', '/api/fx/pending/resolve', 'POST', 1, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00') ON CONFLICT DO NOTHING;


INSERT INTO public.sys_permission VALUES
	(701, 'correction:apply', '提交单据更正', 'correction', '/admin/corrections/apply', 'POST', 1, '冻结单据经白名单字段与原因更正', 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(702, 'mail:segment_list', '联系人分群列表', 'mail', '/api/mail/segment/list', 'GET', 1, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00'),
	(703, 'mail:segment_save', '保存联系人分群', 'mail', '/api/mail/segment/save', 'POST', 1, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00'),
	(704, 'mail:segment_delete', '删除联系人分群', 'mail', '/api/mail/segment/delete', 'POST', 1, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00'),
	(705, 'mail:list_list', '订阅列表列表', 'mail', '/api/mail/list/list', 'GET', 1, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00'),
	(706, 'mail:list_save', '保存订阅列表', 'mail', '/api/mail/list/save', 'POST', 1, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00'),
	(707, 'mail:list_delete', '删除订阅列表', 'mail', '/api/mail/list/delete', 'POST', 1, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00'),
	(708, 'mail:contact_export', '导出联系人个人数据', 'mail', '/api/mail/contact/export', 'GET', 1, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00'),
	(709, 'mail:contact_erase', '彻底删除联系人', 'mail', '/api/mail/contact/erase', 'POST', 1, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00'),
	(710, 'mail:segment_preview', '预览分群人数', 'mail', '/api/mail/segment/preview', 'POST', 1, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00')
ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(711, 'mail:dashboard', '邮件仪表盘', 'mail', '/api/mail/dashboard', 'GET', 1, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00'),
	(712, 'mail:account_health', '发信账号健康', 'mail', '/api/mail/account/health', 'GET', 1, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00'),
	(713, 'mail:domain_auth', '域名认证检查', 'mail', '/api/mail/account/domain-auth', 'GET', 1, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(714, 'mail:template_presets', '邮件模板预设', 'mail', '/api/mail/template/presets', 'GET', 1, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(715, 'inventory:overview', '查看仓库概览', 'inventory', '/api/inventory/overview', 'GET', 1, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00'),
	(716, 'inventory:sku_catalog', '查看 SKU 目录', 'inventory', '/api/inventory/stock/list', 'GET', 1, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00'),
	(717, 'inventory:alerts', '查看库存预警', 'inventory', '/api/inventory/stock/list', 'GET', 1, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00'),
	(718, 'inventory:settings', '仓库设置', 'inventory', '/api/inventory/warehouse/list', 'GET', 1, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(719, 'mail:template_versions', '邮件模板历史版本', 'mail', '/api/mail/template/versions', 'GET', 1, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00'),
	(720, 'mail:template_rollback', '回滚邮件模板版本', 'mail', '/api/mail/template/rollback', 'POST', 1, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00'),
	(721, 'mail:template_variables', '邮件模板变量目录', 'mail', '/api/mail/template/variables', 'GET', 1, NULL, 0, '2026-12-02 00:00:00+00', 0, '2026-12-02 00:00:00+00') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(722, 'order:update', '更新订单（履约/售后/完结/设置）', 'order', '/api/order/update', 'POST', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00'),
	(723, 'inventory:outbound_ship', '仓库出库发包', 'inventory', '/api/inventory/outbound/ship', 'POST', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00'),
	(724, 'inventory:return_receive', '退货入库验货', 'inventory', '/api/inventory/return-inbound/receive', 'POST', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00'),
	(725, 'order:overview', '订单概览页', 'order', '/admin/orders/overview', 'GET', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00'),
	(726, 'order:settings_view', '订单设置页', 'order', '/admin/orders/settings', 'GET', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00'),
	(759, 'order:abandoned_view', '弃购购物车页', 'order', '/admin/cart/abandoned', 'GET', 1, NULL, 0, '2026-12-05 00:00:00+00', 0, '2026-12-05 00:00:00+00'),
	(767, 'order:abandoned_save', '保存弃购设置', 'order', '/admin/cart/abandoned/settings/save', 'POST', 1, NULL, 0, '2026-12-05 00:00:00+00', 0, '2026-12-05 00:00:00+00'),
	(768, 'order:abandoned_coupon', '生成召回优惠券', 'order', '/admin/cart/abandoned/coupon', 'POST', 1, NULL, 0, '2026-12-05 00:00:00+00', 0, '2026-12-05 00:00:00+00'),
	(769, 'order:abandoned_email', '发挽回邮件', 'order', '/admin/cart/abandoned/email', 'POST', 1, NULL, 0, '2026-12-05 00:00:00+00', 0, '2026-12-05 00:00:00+00'),
	(770, 'order:notify_save', '保存订单通知模板', 'order', '/admin/orders/settings/notify/save', 'POST', 1, NULL, 0, '2026-12-05 00:00:00+00', 0, '2026-12-05 00:00:00+00'),
	(764, 'order:discount_list', '折扣规则列表', 'order', '/admin/discounts', 'GET', 1, NULL, 0, '2026-12-06 00:00:00+00', 0, '2026-12-06 00:00:00+00'),
	(765, 'order:discount_save', '保存折扣规则', 'order', '/admin/discounts/save', 'POST', 1, NULL, 0, '2026-12-06 00:00:00+00', 0, '2026-12-06 00:00:00+00'),
	(766, 'order:discount_delete', '删除折扣规则', 'order', '/admin/discounts/delete', 'POST', 1, NULL, 0, '2026-12-06 00:00:00+00', 0, '2026-12-06 00:00:00+00'),
	(727, 'product:overview', '商品概览页', 'product', '/admin/products/overview', 'GET', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00'),
	(728, 'inventory:outbound_list', '仓库待出库页', 'inventory', '/admin/inventory/outbound', 'GET', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00'),
	(729, 'inventory:return_inbound_list', '退货入库页', 'inventory', '/admin/inventory/return-inbound', 'GET', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(730, 'order:dispatch', '分包推单', 'order', '/api/order/update', 'POST', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00'),
	(731, 'order:refund_no_return', '退款不退货', 'order', '/api/order/update', 'POST', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00'),
	(732, 'order:finish', '人工完结', 'order', '/api/order/update', 'POST', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00'),
	(733, 'order:post_adjust', '补记通道费', 'order', '/admin/orders/post-adjustment', 'POST', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00'),
	(734, 'order:replace_item', '凭证换品', 'order', '/api/order/update', 'POST', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00'),
	(735, 'order:reship', '补发', 'order', '/api/order/update', 'POST', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00') ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(736, 'order:pending_list', '待处理订单', 'order', '/admin/orders/pending', 'GET', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00'),
	(737, 'order:completed_list', '已完结订单', 'order', '/admin/orders/completed', 'GET', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00'),
	(738, 'order:aftersale_list', '售后单', 'order', '/admin/returns', 'GET', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00'),
	(739, 'order:profit_view', '查看订单利润', 'order', '/admin/orders/profit', 'GET', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00'),
	(740, 'order:bulk_finish', '批量确认完结', 'order', '/admin/orders/bulk-finish', 'POST', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00')
ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(741, 'order:shipping_address', '修改收货地址', 'order', '/admin/orders/shipping-address', 'POST', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00')
ON CONFLICT DO NOTHING;


INSERT INTO public.sys_permission VALUES
(742, 'payment:settings_view', '支付设置', 'payment', '/admin/payments/settings', 'GET', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00'),
(743, 'payment:tx_list', '支付流水', 'payment', '/admin/payments/transactions', 'GET', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00'),
(744, 'payment:webhook_list', '回调日志', 'payment', '/admin/payments/webhooks', 'GET', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00'),
(745, 'payment:settings_save', '保存支付设置', 'payment', '/admin/payments/settings/save', 'POST', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00'),
(746, 'payment:settings_test', '测试支付通道', 'payment', '/admin/payments/settings/test', 'POST', 1, NULL, 0, '2026-12-03 00:00:00+00', 0, '2026-12-03 00:00:00+00')
ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(747, 'l10n:view', '多语言内容查看', 'l10n', '/api/translations/list', 'GET', 1, NULL, 0, '2026-12-05 00:10:00+00', 0, '2026-12-05 00:10:00+00'),
	(748, 'l10n:export', '多语言内容导出', 'l10n', '/api/translations/export', 'GET', 1, NULL, 0, '2026-12-05 00:10:00+00', 0, '2026-12-05 00:10:00+00'),
	(749, 'l10n:save', '多语言内容写入', 'l10n', '/api/translations/save', 'POST', 1, NULL, 0, '2026-12-05 00:10:00+00', 0, '2026-12-05 00:10:00+00'),
	(750, 'l10n:import', '多语言内容导入', 'l10n', '/api/translations/import', 'POST', 1, NULL, 0, '2026-12-05 00:10:00+00', 0, '2026-12-05 00:10:00+00'),
	(751, 'l10n:ai', 'AI 预译与批量审核', 'l10n', '/api/translations/ai', 'POST', 1, NULL, 0, '2026-12-05 02:40:00+00', 0, '2026-12-05 02:40:00+00'),
	(752, 'l10n:settings', 'AI 预译设置', 'l10n', '/api/translations/settings', 'POST', 1, NULL, 0, '2026-12-05 02:40:00+00', 0, '2026-12-05 02:40:00+00'),
	(753, 'system:diagnostics', '查看运行诊断', 'system', '/admin/system/diagnostics', 'GET', 1, NULL, 0, '2026-12-05 04:30:00+00', 0, '2026-12-05 04:30:00+00'),
	(756, 'l10n:batch', '多语言批量写入', 'l10n', '/api/translations/save-batch', 'POST', 1, NULL, 0, '2026-12-08 07:40:00+00', 0, '2026-12-08 07:40:00+00'),
	(757, 'inventory:reason_delete', '删除变动原因', 'inventory', '/api/inventory/reason/delete', 'POST', 1, NULL, 0, '2026-12-08 14:20:00+00', 0, '2026-12-08 14:20:00+00'),
	(758, 'user:customer_create', '新建客户', 'user', '/api/customer/create', 'POST', 1, NULL, 0, '2026-12-09 00:00:00+00', 0, '2026-12-09 00:00:00+00')
ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(816, 'project:script_update', '修改站点脚本', 'project', '/admin/settings/scripts/save', 'POST', 1, '站点自定义脚本会在访客页执行，独立于普通项目更新权限', 0, '2026-12-15 00:00:00+00', 0, '2026-12-15 00:00:00+00')
ON CONFLICT DO NOTHING;
INSERT INTO public.sys_permission VALUES
	(817, 'project:theme_preset', '套用主题预设', 'project', '/api/theme/preset', 'POST', 1, NULL, 0, '2026-12-16 00:00:00+00', 0, '2026-12-16 00:00:00+00'),
	(818, 'project:theme_export', '导出主题设置', 'project', '/api/theme/export', 'GET', 1, NULL, 0, '2026-12-16 00:00:00+00', 0, '2026-12-16 00:00:00+00'),
	(819, 'project:theme_import', '导入主题设置', 'project', '/api/theme/import', 'POST', 1, NULL, 0, '2026-12-16 00:00:00+00', 0, '2026-12-16 00:00:00+00'),
	(820, 'project:theme_copy', '复制主题设置', 'project', '/api/theme/copy', 'POST', 1, NULL, 0, '2026-12-16 00:00:00+00', 0, '2026-12-16 00:00:00+00'),
	(771, 'openapi:read', '开放 API 发现', 'openapi', '/api/v1/capabilities.json', 'GET', 1, NULL, 0, '2026-12-16 00:00:00+00', 0, '2026-12-16 00:00:00+00')
ON CONFLICT DO NOTHING;

INSERT INTO public.sys_permission VALUES
	(772, 'imbot:bot_list', 'IM 机器人列表', 'imbot', '/api/imbot/bot/list', 'GET', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00'),
	(773, 'imbot:bot_save', '保存 IM 机器人', 'imbot', '/api/imbot/bot/save', 'POST', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00'),
	(774, 'imbot:bot_delete', '删除 IM 机器人', 'imbot', '/api/imbot/bot/delete', 'POST', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00'),
	(775, 'imbot:bot_status', '启停 IM 机器人', 'imbot', '/api/imbot/bot/status', 'POST', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00'),
	(776, 'imbot:bot_test', '测试 IM 机器人发送', 'imbot', '/api/imbot/bot/test', 'POST', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00'),
	(777, 'imbot:report_list', 'IM 汇报任务列表', 'imbot', '/api/imbot/report/list', 'GET', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00'),
	(778, 'imbot:report_save', '保存 IM 汇报任务', 'imbot', '/api/imbot/report/save', 'POST', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00'),
	(779, 'imbot:report_delete', '删除 IM 汇报任务', 'imbot', '/api/imbot/report/delete', 'POST', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00'),
	(780, 'imbot:report_run', '立即发送 IM 汇报', 'imbot', '/api/imbot/report/run', 'POST', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00'),
	(781, 'imbot:delivery_list', 'IM 投递日志列表', 'imbot', '/api/imbot/delivery/list', 'GET', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00'),
	(782, 'imbot:bind_list', 'IM 绑定列表', 'imbot', '/api/imbot/binding/list', 'GET', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00'),
	(783, 'imbot:bind_code', '生成 IM 绑定码', 'imbot', '/api/imbot/binding/code', 'POST', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00'),
	(784, 'imbot:bind_delete', '解除 IM 绑定', 'imbot', '/api/imbot/binding/delete', 'POST', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00'),
	(785, 'livechat:conv_list', '在线客服会话列表', 'livechat', '/api/livechat/conversations', 'GET', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00'),
	(786, 'livechat:reply', '在线客服回复', 'livechat', '/api/livechat/reply', 'POST', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00'),
	(787, 'livechat:takeover', '在线客服人工接管', 'livechat', '/api/livechat/takeover', 'POST', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00'),
	(788, 'livechat:release', '在线客服交回AI', 'livechat', '/api/livechat/release', 'POST', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00'),
	(789, 'livechat:close', '结束在线客服会话', 'livechat', '/api/livechat/close', 'POST', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00'),
	(790, 'livechat:presence', '切换客服在线状态', 'livechat', '/api/livechat/presence', 'POST', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00'),
	(791, 'livechat:settings_view', '查看客服设置', 'livechat', '/api/livechat/settings', 'GET', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00'),
	(792, 'livechat:settings_save', '保存客服设置', 'livechat', '/api/livechat/settings', 'POST', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00'),
	(793, 'livechat:conv_detail', '在线客服会话详情', 'livechat', '/api/livechat/conversations/detail', 'GET', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00'),
	(794, 'livechat:stream', '在线客服实时事件流', 'livechat', '/api/livechat/stream', 'GET', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00'),
	(795, 'imbot:bind_direct', '从通讯录直接绑定 IM', 'imbot', '/api/imbot/binding/direct', 'POST', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00'),
	(796, 'livechat:dissolve_room', '解散客服专属群', 'livechat', '/api/livechat/dissolve-room', 'POST', 1, NULL, 0, '2026-12-18 00:00:00+00', 0, '2026-12-18 00:00:00+00')
ON CONFLICT DO NOTHING;

-- 多前台站点、发布目标、站点默认内容模板与蓝图可见性 API 权限点
INSERT INTO public.sys_permission VALUES
	(797, 'project:site_list', '站点列表', 'project', '/api/sites/list', 'GET', 1, NULL, 0, '2026-12-20 00:00:00+00', 0, '2026-12-20 00:00:00+00'),
	(798, 'project:site_get', '站点详情', 'project', '/api/sites/{id}', 'GET', 1, NULL, 0, '2026-12-20 00:00:00+00', 0, '2026-12-20 00:00:00+00'),
	(799, 'project:site_create', '新建站点', 'project', '/api/sites/create', 'POST', 1, NULL, 0, '2026-12-20 00:00:00+00', 0, '2026-12-20 00:00:00+00'),
	(800, 'project:site_appearance', '应用站点外观', 'project', '/api/sites/appearance', 'POST', 1, NULL, 0, '2026-12-20 00:00:00+00', 0, '2026-12-20 00:00:00+00'),
	(801, 'project:site_activate', '启用站点', 'project', '/api/sites/{id}/activate', 'POST', 1, NULL, 0, '2026-12-20 00:00:00+00', 0, '2026-12-20 00:00:00+00'),
	(802, 'project:site_disable', '停用站点', 'project', '/api/sites/{id}/disable', 'POST', 1, NULL, 0, '2026-12-20 00:00:00+00', 0, '2026-12-20 00:00:00+00'),
	(803, 'project:site_default', '设默认站点', 'project', '/api/sites/{id}/default', 'POST', 1, NULL, 0, '2026-12-20 00:00:00+00', 0, '2026-12-20 00:00:00+00'),
	(804, 'project:site_delete', '删除草稿站点', 'project', '/api/sites/{id}', 'DELETE', 1, NULL, 0, '2026-12-20 00:00:00+00', 0, '2026-12-20 00:00:00+00'),
	(805, 'project:site_domain_bind', '绑定站点域名', 'project', '/api/sites/domains', 'POST', 1, NULL, 0, '2026-12-20 00:00:00+00', 0, '2026-12-20 00:00:00+00'),
	(806, 'project:site_domain_verify', '验证站点域名', 'project', '/api/sites/{id}/domains/{domain}/verify', 'POST', 1, NULL, 0, '2026-12-20 00:00:00+00', 0, '2026-12-20 00:00:00+00'),
	(807, 'project:site_domain_unbind', '解绑站点域名', 'project', '/api/sites/{id}/domains/{domain}', 'DELETE', 1, NULL, 0, '2026-12-20 00:00:00+00', 0, '2026-12-20 00:00:00+00'),
	(808, 'presentation:target_set', '设置发布目标', 'presentation', '/api/presentation/targets/set', 'POST', 1, NULL, 0, '2026-12-20 00:00:00+00', 0, '2026-12-20 00:00:00+00'),
	(809, 'presentation:target_replace', '替换发布目标', 'presentation', '/api/presentation/targets/replace', 'POST', 1, NULL, 0, '2026-12-20 00:00:00+00', 0, '2026-12-20 00:00:00+00'),
	(810, 'presentation:target_list', '发布目标列表', 'presentation', '/api/presentation/targets/list', 'GET', 1, NULL, 0, '2026-12-20 00:00:00+00', 0, '2026-12-20 00:00:00+00'),
	(811, 'contenttemplate:site_binding_list', '站点默认模板列表', 'contenttemplate', '/api/content-template/site-bindings/list', 'GET', 1, NULL, 0, '2026-12-20 00:00:00+00', 0, '2026-12-20 00:00:00+00'),
	(812, 'contenttemplate:site_binding_set', '设置站点默认模板', 'contenttemplate', '/api/content-template/site-bindings/set', 'POST', 1, NULL, 0, '2026-12-20 00:00:00+00', 0, '2026-12-20 00:00:00+00'),
	(813, 'blueprint:visible', '可见蓝图列表', 'blueprint', '/api/blueprint/visible', 'GET', 1, NULL, 0, '2026-12-20 00:00:00+00', 0, '2026-12-20 00:00:00+00'),
	(814, 'blueprint:save_from_page', '从页面保存蓝图', 'blueprint', '/api/blueprint/save-from-page', 'POST', 1, NULL, 0, '2026-12-20 00:00:00+00', 0, '2026-12-20 00:00:00+00'),
	(815, 'blueprint:init_for_project', '按工程初始化蓝图', 'blueprint', '/api/blueprint/init-for-project', 'GET', 1, NULL, 0, '2026-12-20 00:00:00+00', 0, '2026-12-20 00:00:00+00')
ON CONFLICT DO NOTHING;

-- 后台列表通用导出权限点（按资源拆分，独立授权；与 sys_casbin_rule 8563..8598 对齐）
INSERT INTO public.sys_permission VALUES
	(821, 'product:export', '导出商品', 'product', '/api/product/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(822, 'product:category_export', '导出商品分类', 'product', '/api/product/category/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(823, 'product:brand_export', '导出商品品牌', 'product', '/api/product/brand/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(824, 'product:tag_export', '导出商品标签', 'product', '/api/product/tag/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(825, 'product:attribute_export', '导出商品属性', 'product', '/api/product/attribute/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(826, 'order:export', '导出订单', 'order', '/api/order/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(827, 'order:aftersale_export', '导出售后单', 'order', '/api/order/aftersale/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(828, 'order:coupon_export', '导出优惠码', 'order', '/api/order/coupon/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(829, 'order:discount_export', '导出折扣规则', 'order', '/api/order/discount/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(830, 'order:abandoned_export', '导出弃购购物车', 'order', '/api/order/abandoned/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(831, 'user:customer_export', '导出客户', 'user', '/api/user/customer/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(832, 'content:export', '导出文章', 'content', '/api/content/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(833, 'content:category_export', '导出文章分类', 'content', '/api/content/category/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(834, 'page:export', '导出页面', 'page', '/api/page/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(835, 'page:form_inbox_export', '导出表单收件', 'page', '/api/page/form-inbox/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(836, 'block:export', '导出区块', 'block', '/api/block/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(837, 'contenttemplate:export', '导出内容模板', 'contenttemplate', '/api/content-template/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(838, 'navigation:export', '导出导航菜单', 'navigation', '/api/navigation/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(839, 'comment:export', '导出评论', 'comment', '/api/comment/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(840, 'inventory:warehouse_export', '导出仓库', 'inventory', '/api/inventory/warehouse/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(841, 'inventory:stock_export', '导出库存 SKU', 'inventory', '/api/inventory/stock/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(842, 'inventory:movement_export', '导出库存流水', 'inventory', '/api/inventory/movement/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(843, 'inventory:transfer_export', '导出库存调拨', 'inventory', '/api/inventory/transfer/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(844, 'inventory:reason_export', '导出变动原因', 'inventory', '/api/inventory/reason/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(845, 'inventory:purchase_export', '导出采购单', 'inventory', '/api/inventory/purchase/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(846, 'inventory:source_export', '导出货源', 'inventory', '/api/inventory/source/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(847, 'mail:campaign_export', '导出群发活动', 'mail', '/api/mail/campaign/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(848, 'mail:segment_export', '导出联系人分群', 'mail', '/api/mail/segment/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(849, 'mail:template_export', '导出邮件模板', 'mail', '/api/mail/template/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(850, 'mail:automation_export', '导出自动化任务', 'mail', '/api/mail/automation/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(851, 'masterdata:change_export', '导出主数据变更记录', 'masterdata', '/api/masterdata/change/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(852, 'admin:export', '导出管理员', 'admin', '/api/admin/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(853, 'role:export', '导出角色', 'role', '/api/role/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(854, 'permission:export', '导出权限资源', 'permission', '/api/permission/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(855, 'menu:export', '导出菜单', 'menu', '/api/menu/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(856, 'datarule:export', '导出数据权限', 'datarule', '/api/datarule/export', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00'),
	(857, 'system:audit_view', '查看操作与审计日志', 'admin', '/admin/system/audit-logs', 'GET', 1, NULL, 0, '2026-12-22 00:00:00+00', 0, '2026-12-22 00:00:00+00')
ON CONFLICT DO NOTHING;


SELECT pg_catalog.setval('public.sys_permission_id_seq', (SELECT MAX(id) FROM public.sys_permission), true);
