-- @phase ddl
CREATE TABLE public.business_entities (
    id uuid PRIMARY KEY,
    code text NOT NULL UNIQUE CHECK (char_length(code) BETWEEN 1 AND 64),
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','disabled')),
    auth_revision bigint NOT NULL DEFAULT 1 CHECK (auth_revision > 0),
    create_by bigint NOT NULL,
    update_by bigint NOT NULL,
    reason text NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 64),
    create_time timestamptz NOT NULL,
    update_time timestamptz NOT NULL
);
ALTER TABLE public.business_entities ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.business_entities FORCE ROW LEVEL SECURITY;
CREATE TRIGGER be_identity BEFORE UPDATE OR DELETE ON public.business_entities
    FOR EACH ROW EXECUTE FUNCTION public.be_identity_guard('id','code');
