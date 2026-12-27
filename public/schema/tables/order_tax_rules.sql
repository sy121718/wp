-- @phase ddl
CREATE TABLE public.order_tax_rules (id uuid PRIMARY KEY, project_id uuid NOT NULL, site_id varchar(36) DEFAULT '' NOT NULL, name varchar(80) NOT NULL, country varchar(2) DEFAULT '*' NOT NULL, province varchar(60) DEFAULT '*' NOT NULL, rate_ppm bigint NOT NULL CHECK(rate_ppm BETWEEN 0 AND 1000000), prices_include_tax boolean DEFAULT false NOT NULL, tax_shipping boolean DEFAULT false NOT NULL, enabled boolean DEFAULT true NOT NULL, update_by bigint DEFAULT 0 NOT NULL, update_time timestamptz DEFAULT now() NOT NULL, UNIQUE(project_id,site_id,country,province));
ALTER TABLE public.order_tax_rules ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.order_tax_rules FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.order_tax_rules USING (project_id = NULLIF(current_setting('app.project_id',true),'')::uuid) WITH CHECK (project_id = NULLIF(current_setting('app.project_id',true),'')::uuid);
-- @phase idx
CREATE INDEX idx_order_tax_rules_project ON public.order_tax_rules(project_id);
