-- table: discount_rule_conditions（折扣规则条件行：同一规则内多行 AND）

-- @phase ddl
CREATE TABLE public.discount_rule_conditions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    rule_id uuid NOT NULL,
    kind text NOT NULL,
    values jsonb DEFAULT '[]'::jsonb NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE ONLY public.discount_rule_conditions FORCE ROW LEVEL SECURITY;

ALTER TABLE public.discount_rule_conditions ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.discount_rule_conditions USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.discount_rule_conditions
    ADD CONSTRAINT discount_rule_conditions_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_discount_rule_conditions_rule ON public.discount_rule_conditions USING btree (rule_id);

-- @phase fk
ALTER TABLE ONLY public.discount_rule_conditions
    ADD CONSTRAINT discount_rule_conditions_rule_id_fkey FOREIGN KEY (rule_id) REFERENCES public.discount_rules(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.discount_rule_conditions IS '折扣规则条件：kind + values（json 字符串数组，如 products=[id..]、user_roles=[..]、first_order、min_subtotal=[分]）';
