-- table: seo_budgets（工程币种预算）
-- 费用预留与结算都用 numeric；不允许预留超过剩余额度。

-- @phase ddl
CREATE TABLE public.seo_budgets (
    project_id uuid NOT NULL,
    currency text NOT NULL,
    limit_amount numeric(18,6) NOT NULL DEFAULT 0,
    reserved_amount numeric(18,6) NOT NULL DEFAULT 0,
    spent_amount numeric(18,6) NOT NULL DEFAULT 0,
    create_time timestamp with time zone NOT NULL DEFAULT now(),
    update_time timestamp with time zone NOT NULL DEFAULT now(),
    CONSTRAINT seo_budgets_pkey PRIMARY KEY (project_id, currency)
);

ALTER TABLE ONLY public.seo_budgets FORCE ROW LEVEL SECURITY;

ALTER TABLE public.seo_budgets ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.seo_budgets
    USING ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))
    WITH CHECK ((project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid));

-- @phase constr
ALTER TABLE ONLY public.seo_budgets
    ADD CONSTRAINT seo_budgets_amounts_check CHECK (
        limit_amount >= 0 AND reserved_amount >= 0 AND spent_amount >= 0
        AND reserved_amount + spent_amount <= limit_amount
    );

ALTER TABLE ONLY public.seo_budgets
    ADD CONSTRAINT seo_budgets_currency_check CHECK (char_length(currency) = 3);

-- @phase fk
ALTER TABLE ONLY public.seo_budgets
    ADD CONSTRAINT seo_budgets_project_id_fkey FOREIGN KEY (project_id)
    REFERENCES public.projects(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.seo_budgets IS '工程币种预算：limit/reserved/spent 全为 numeric，预留超限即拒绝';
