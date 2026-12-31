-- @phase ddl
CREATE TABLE public.page_design_resets (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL,
    theme_id uuid NOT NULL,
    site_id uuid,
    scope text NOT NULL,
    target_name text NOT NULL,
    affected integer NOT NULL CHECK (affected > 0),
    snapshot jsonb NOT NULL,
    create_time timestamptz NOT NULL,
    restored_at timestamptz
);
ALTER TABLE public.page_design_resets ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.page_design_resets FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.page_design_resets
    USING (project_id = NULLIF(current_setting('app.project_id',true),'')::uuid)
    WITH CHECK (project_id = NULLIF(current_setting('app.project_id',true),'')::uuid);

-- @phase idx
CREATE INDEX idx_page_design_resets_history ON public.page_design_resets(project_id,theme_id,create_time DESC);

-- @phase fk
ALTER TABLE public.page_design_resets ADD CONSTRAINT fk_page_design_resets_project
    FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;
