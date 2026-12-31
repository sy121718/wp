-- @phase ddl
CREATE TABLE public.business_entity_members (
    subject_id uuid NOT NULL, admin_id bigint NOT NULL CHECK (admin_id > 0),
    status text NOT NULL CHECK (status IN ('active','revoked')),
    create_by bigint NOT NULL,
    update_by bigint NOT NULL,
    reason text NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 64),
    create_time timestamptz NOT NULL,
    update_time timestamptz NOT NULL
);
ALTER TABLE public.business_entity_members ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.business_entity_members FORCE ROW LEVEL SECURITY;
CREATE TRIGGER be_identity BEFORE UPDATE OR DELETE ON public.business_entity_members
    FOR EACH ROW EXECUTE FUNCTION public.be_identity_guard('subject_id','admin_id');

-- @phase constr
ALTER TABLE public.business_entity_members ADD PRIMARY KEY (subject_id,admin_id);

-- @phase fk
ALTER TABLE public.business_entity_members ADD FOREIGN KEY (subject_id) REFERENCES public.business_entities(id) ON DELETE RESTRICT;
ALTER TABLE public.business_entity_members ADD FOREIGN KEY (admin_id) REFERENCES public.sys_admin(id) ON DELETE RESTRICT;
