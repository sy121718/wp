-- table: sys_i18n_revision（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase ddl
CREATE TABLE public.sys_i18n_revision (
    id smallint DEFAULT 1 NOT NULL,
    revision bigint DEFAULT 0 NOT NULL,
    update_time timestamp with time zone,
    manifest_sha256 text,
    classified_at timestamp with time zone,
    seed_update_time timestamp with time zone,
    CONSTRAINT ck_sys_i18n_revision_single CHECK ((id = 1))
);

-- @phase constr
ALTER TABLE ONLY public.sys_i18n_revision
    ADD CONSTRAINT sys_i18n_revision_pkey PRIMARY KEY (id);

-- @phase comment
COMMENT ON TABLE public.sys_i18n_revision IS '词条资源版本与种子同步水位（单行）';

COMMENT ON COLUMN public.sys_i18n_revision.revision IS '资源版本号';

COMMENT ON COLUMN public.sys_i18n_revision.update_time IS '资源版本最后更新时间';

COMMENT ON COLUMN public.sys_i18n_revision.manifest_sha256 IS '实例已接受的内嵌词条摘要，空值表示未初始化';

COMMENT ON COLUMN public.sys_i18n_revision.classified_at IS '首次分类完成时刻';

COMMENT ON COLUMN public.sys_i18n_revision.seed_update_time IS '种子同步水位最后更新时间';

-- @phase data
INSERT INTO public.sys_i18n_revision (id, revision, update_time) VALUES
	(1, 0, '2026-11-15 20:36:53.683+08') ON CONFLICT DO NOTHING;
