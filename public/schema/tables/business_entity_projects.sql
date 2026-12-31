-- @phase ddl
CREATE TABLE public.business_entity_projects (
    project_id uuid PRIMARY KEY, subject_id uuid NOT NULL,
    create_by bigint NOT NULL,
    update_by bigint NOT NULL,
    reason text NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 64),
    create_time timestamptz NOT NULL,
    update_time timestamptz NOT NULL
);
ALTER TABLE public.business_entity_projects ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.business_entity_projects FORCE ROW LEVEL SECURITY;
CREATE TRIGGER be_identity BEFORE UPDATE OR DELETE ON public.business_entity_projects
    FOR EACH ROW EXECUTE FUNCTION public.be_identity_guard('subject_id','project_id');

-- @phase constr
ALTER TABLE public.business_entity_projects ADD UNIQUE (subject_id,project_id);

-- @phase fk
ALTER TABLE public.business_entity_projects ADD FOREIGN KEY (subject_id) REFERENCES public.business_entities(id) ON DELETE RESTRICT;
ALTER TABLE public.business_entity_projects ADD FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE RESTRICT;
