-- table: domain_claims（平台级域名全局排他占用表：管理域名与访客域名共用主键裁决并发冲突）

-- @phase ddl
CREATE TABLE public.domain_claims (
    domain text NOT NULL,
    purpose text NOT NULL,
    project_id uuid,
    claim_revision bigint DEFAULT 1 NOT NULL,
    verify_status text DEFAULT 'pending'::text NOT NULL,
    verify_token text DEFAULT ''::text NOT NULL,
    verified_at timestamp with time zone,
    cert_status text DEFAULT 'unmanaged'::text NOT NULL,
    cert_expires_at timestamp with time zone,
    apply_state text DEFAULT 'pending'::text NOT NULL,
    applied_revision bigint DEFAULT 0 NOT NULL,
    last_error text DEFAULT ''::text NOT NULL,
    next_retry_at timestamp with time zone,
    revoked_at timestamp with time zone,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT domain_claims_purpose_check CHECK ((purpose = ANY (ARRAY['admin'::text, 'storefront'::text]))),
    CONSTRAINT domain_claims_verify_status_check CHECK ((verify_status = ANY (ARRAY['pending'::text, 'verified'::text, 'disabled'::text]))),
    CONSTRAINT domain_claims_cert_status_check CHECK ((cert_status = ANY (ARRAY['unmanaged'::text, 'pending'::text, 'ready'::text, 'error'::text, 'external'::text]))),
    CONSTRAINT domain_claims_apply_state_check CHECK ((apply_state = ANY (ARRAY['pending'::text, 'applied'::text, 'retry'::text, 'revoked'::text]))),
    CONSTRAINT domain_claims_domain_check CHECK (((char_length(domain) > 0) AND (char_length(domain) <= 253) AND (domain = lower(domain))))
);

-- @phase constr
ALTER TABLE ONLY public.domain_claims
    ADD CONSTRAINT domain_claims_pkey PRIMARY KEY (domain);

ALTER TABLE ONLY public.domain_claims
    ADD CONSTRAINT domain_claims_domain_purpose_key UNIQUE (domain, purpose);

-- @phase idx
CREATE INDEX idx_domain_claims_purpose_state ON public.domain_claims USING btree (purpose, apply_state, next_retry_at);

CREATE INDEX idx_domain_claims_project ON public.domain_claims USING btree (project_id) WHERE (project_id IS NOT NULL);

-- @phase comment
COMMENT ON TABLE public.domain_claims IS '平台级域名全局排他占用表：不开启工程 RLS，不向普通工程暴露其他工程信息';
COMMENT ON COLUMN public.domain_claims.purpose IS 'admin=管理域名 / storefront=访客站点域名';
COMMENT ON COLUMN public.domain_claims.claim_revision IS '归属代次：登记、转移或重新分配时递增，已撤销代次不得重新生效';
COMMENT ON COLUMN public.domain_claims.verify_status IS '归属验证状态：pending / verified / disabled';
COMMENT ON COLUMN public.domain_claims.cert_status IS '证书可用性：unmanaged / pending / ready / error / external';
