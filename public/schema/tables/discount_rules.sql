-- table: discount_rules（折扣规则：条件组 + 动作，按优先级在结算/下单时评估）

-- @phase ddl
CREATE TABLE public.discount_rules (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    name text NOT NULL,
    status smallint DEFAULT 1 NOT NULL,
    priority integer DEFAULT 100 NOT NULL,
    stackable boolean DEFAULT true NOT NULL,
    stop_further boolean DEFAULT false NOT NULL,
    starts_at timestamp with time zone,
    ends_at timestamp with time zone,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL,
    conditions jsonb DEFAULT '[]'::jsonb NOT NULL,
    actions jsonb DEFAULT '[]'::jsonb NOT NULL,
    CONSTRAINT discount_rules_status_check CHECK ((status = ANY (ARRAY[0, 1]))),
    CONSTRAINT discount_rules_window_check CHECK (((starts_at IS NULL) OR (ends_at IS NULL) OR (ends_at > starts_at)))
);

ALTER TABLE ONLY public.discount_rules FORCE ROW LEVEL SECURITY;

ALTER TABLE public.discount_rules ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.discount_rules USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.discount_rules
    ADD CONSTRAINT discount_rules_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_discount_rules_project ON public.discount_rules USING btree (project_id, status, priority);

-- @phase fk
ALTER TABLE ONLY public.discount_rules
    ADD CONSTRAINT discount_rules_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.discount_rules IS '折扣规则：条件组（AND）+ 动作，按 priority 顺序评估；stackable/stop_further 控制叠加';
