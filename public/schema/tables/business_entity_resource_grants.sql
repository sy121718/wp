-- @phase ddl
CREATE TABLE public.business_entity_resource_grants (
    subject_id uuid NOT NULL, admin_id bigint NOT NULL, resource_kind text NOT NULL,
    resource_key text NOT NULL CHECK (char_length(resource_key) BETWEEN 1 AND 80),
    capability text NOT NULL, status text NOT NULL CHECK (status IN ('active','revoked')),
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    CHECK ((resource_kind IN ('product','article') AND capability IN ('view','edit','launch'))
        OR (resource_kind IN ('product_brand','product_category','article_category','block','translation','media') AND capability IN ('view','edit'))
        OR (resource_kind IN ('warehouse','sku','stock') AND capability IN ('view','stock'))),
    create_by bigint NOT NULL,
    update_by bigint NOT NULL,
    reason text NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 64),
    create_time timestamptz NOT NULL,
    update_time timestamptz NOT NULL
);
ALTER TABLE public.business_entity_resource_grants ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.business_entity_resource_grants FORCE ROW LEVEL SECURITY;
CREATE TRIGGER be_identity BEFORE UPDATE OR DELETE ON public.business_entity_resource_grants
    FOR EACH ROW EXECUTE FUNCTION public.be_identity_guard('subject_id','admin_id','resource_kind','resource_key','capability');

-- @phase constr
ALTER TABLE public.business_entity_resource_grants ADD PRIMARY KEY (subject_id,admin_id,resource_kind,resource_key,capability);

-- @phase fk
ALTER TABLE public.business_entity_resource_grants ADD FOREIGN KEY (subject_id,admin_id) REFERENCES public.business_entity_members(subject_id,admin_id) ON DELETE RESTRICT;
