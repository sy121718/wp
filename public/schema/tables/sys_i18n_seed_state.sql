-- table: sys_i18n_seed_state（词条种子同步水位；单行表）

-- @phase ddl
CREATE TABLE public.sys_i18n_seed_state (
    id smallint DEFAULT 1 NOT NULL,
    manifest_sha256 text NOT NULL,
    classified_at timestamp with time zone,
    update_time timestamp with time zone
);

-- @phase constr
ALTER TABLE ONLY public.sys_i18n_seed_state
    ADD CONSTRAINT sys_i18n_seed_state_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.sys_i18n_seed_state
    ADD CONSTRAINT ck_sys_i18n_seed_state_single CHECK (id = 1);

-- @phase comment
COMMENT ON TABLE public.sys_i18n_seed_state IS '词条种子同步水位：记录实例已接受的内嵌种子摘要与首次分类时刻';

COMMENT ON COLUMN public.sys_i18n_seed_state.manifest_sha256 IS '已接受的内嵌种子 manifest 摘要（public/lang）';

COMMENT ON COLUMN public.sys_i18n_seed_state.classified_at IS '首次分类完成时刻；为空表示尚未与改动前的默认词库对照分类';

COMMENT ON COLUMN public.sys_i18n_seed_state.update_time IS '本行最后更新时间';
