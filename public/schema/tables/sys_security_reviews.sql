-- table: sys_security_reviews（仅超级管理员可见的平台级短期业务风控异常与最新复核结论）
-- @phase ddl
CREATE TABLE public.sys_security_reviews (
    id uuid NOT NULL,
    version bigint NOT NULL DEFAULT 1 CHECK (version >= 1),
    action varchar(32) NOT NULL,
    provider varchar(32) NOT NULL,
    fingerprint varchar(32) NOT NULL,
    reasons varchar(512) NOT NULL,
    score smallint NOT NULL CHECK (score BETWEEN 0 AND 100),
    challenge_suggested boolean NOT NULL,
    challenge_required boolean NOT NULL,
    suggested boolean NOT NULL,
    denied boolean NOT NULL,
    status integer NOT NULL,
    verdict varchar(16) NOT NULL DEFAULT '' CHECK (verdict IN ('','false_positive','malicious')),
    reviewed_by bigint NOT NULL DEFAULT 0,
    reviewed_at timestamptz,
    create_time timestamptz NOT NULL,
    update_time timestamptz NOT NULL,
    expires_at timestamptz NOT NULL CHECK (expires_at > create_time)
);
-- @phase constr
ALTER TABLE ONLY public.sys_security_reviews ADD CONSTRAINT sys_security_reviews_pkey PRIMARY KEY (id);
-- @phase idx
CREATE INDEX idx_security_reviews_time ON public.sys_security_reviews (create_time DESC,id DESC);
CREATE INDEX idx_security_reviews_expiry ON public.sys_security_reviews (expires_at);
-- @phase comment
COMMENT ON TABLE public.sys_security_reviews IS '业务风控异常和最新人工复核，仅保存匿名短期画像及决策事实，不保存账号、IP、请求头和追踪标识';
