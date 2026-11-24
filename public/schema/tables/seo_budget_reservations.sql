-- table: seo_budget_reservations（预算预留流水）
-- 预留先占用额度；结算释放预留并按实际费用入账；释放只退回预留。

-- @phase ddl
CREATE TABLE public.seo_budget_reservations (
    id uuid NOT NULL,
    project_id uuid NOT NULL,
    currency text NOT NULL,
    amount numeric(18,6) NOT NULL,
    actual_amount numeric(18,6),
    status text NOT NULL DEFAULT 'reserved',
    settled_at timestamp with time zone,
    create_time timestamp with time zone NOT NULL DEFAULT now(),
    update_time timestamp with time zone NOT NULL DEFAULT now(),
    CONSTRAINT seo_budget_reservations_pkey PRIMARY KEY (id)
);

ALTER TABLE ONLY public.seo_budget_reservations FORCE ROW LEVEL SECURITY;

ALTER TABLE public.seo_budget_reservations ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.seo_budget_reservations
    USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))
    WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.seo_budget_reservations
    ADD CONSTRAINT seo_budget_reservations_amount_check CHECK (amount > 0);

ALTER TABLE ONLY public.seo_budget_reservations
    ADD CONSTRAINT seo_budget_reservations_actual_check CHECK (
        actual_amount IS NULL OR actual_amount >= 0
    );

ALTER TABLE ONLY public.seo_budget_reservations
    ADD CONSTRAINT seo_budget_reservations_status_check CHECK (
        status IN ('reserved', 'settled', 'released')
    );

-- @phase idx
CREATE INDEX idx_seo_budget_reservations_project ON public.seo_budget_reservations
    USING btree (project_id, create_time DESC, id DESC);

-- @phase fk
ALTER TABLE ONLY public.seo_budget_reservations
    ADD CONSTRAINT seo_budget_reservations_project_id_fkey FOREIGN KEY (project_id)
    REFERENCES public.projects(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.seo_budget_reservations
    ADD CONSTRAINT seo_budget_reservations_budget_fkey FOREIGN KEY (project_id, currency)
    REFERENCES public.seo_budgets(project_id, currency) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.seo_budget_reservations IS '预算预留流水：reserved / settled / released，实际费用不超过预留';
