-- table: discount_rule_actions（折扣规则动作行：percent / fixed / bogo / cheapest / set_price / free_shipping）

-- @phase ddl
CREATE TABLE public.discount_rule_actions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    rule_id uuid NOT NULL,
    kind text NOT NULL,
    value bigint DEFAULT 0 NOT NULL,
    params jsonb DEFAULT '{}'::jsonb NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE ONLY public.discount_rule_actions FORCE ROW LEVEL SECURITY;

ALTER TABLE public.discount_rule_actions ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.discount_rule_actions USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)) WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.discount_rule_actions
    ADD CONSTRAINT discount_rule_actions_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_discount_rule_actions_rule ON public.discount_rule_actions USING btree (rule_id);

-- @phase fk
ALTER TABLE ONLY public.discount_rule_actions
    ADD CONSTRAINT discount_rule_actions_rule_id_fkey FOREIGN KEY (rule_id) REFERENCES public.discount_rules(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.discount_rule_actions IS '折扣规则动作：kind + value（percent 为 1–100，fixed 为分）+ params（bogo 等扩展参数）';
