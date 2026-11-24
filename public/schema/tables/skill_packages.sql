-- table: skill_packages（内置技能包目录）
-- 全局定义，不绑定工程；工程启停见 skill_bindings。

-- @phase ddl
CREATE TABLE public.skill_packages (
    skill_key text NOT NULL,
    name text NOT NULL,
    source text NOT NULL DEFAULT 'builtin',
    license text NOT NULL DEFAULT '',
    manifest jsonb NOT NULL DEFAULT '{}'::jsonb,
    status text NOT NULL DEFAULT 'active',
    create_time timestamp with time zone NOT NULL DEFAULT now(),
    update_time timestamp with time zone NOT NULL DEFAULT now()
);

ALTER TABLE ONLY public.skill_packages ADD CONSTRAINT skill_packages_pkey PRIMARY KEY (skill_key);

ALTER TABLE ONLY public.skill_packages
    ADD CONSTRAINT skill_packages_status_check CHECK (status IN ('active', 'disabled'));

-- @phase comment
COMMENT ON TABLE public.skill_packages IS '技能包目录；当前只含内置原生技能';
