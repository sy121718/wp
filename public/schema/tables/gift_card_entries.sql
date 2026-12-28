-- table: gift_card_entries
-- @phase ddl
CREATE TABLE public.gift_card_entries (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL,
    site_id uuid NOT NULL,
    card_id uuid NOT NULL,
    kind text NOT NULL CHECK(kind IN ('issue','top_up','freeze','unfreeze','extend','charge','refund')),
    delta bigint NOT NULL,
    balance_after bigint NOT NULL CHECK(balance_after>=0),
    days integer NOT NULL DEFAULT 0,
    order_id bigint,
    order_no text NOT NULL DEFAULT '',
    operator_id bigint NOT NULL DEFAULT 0,
    reason text NOT NULL DEFAULT '',
    create_time timestamptz NOT NULL,
    CHECK ((kind='charge' AND delta<0 OR kind='refund' AND delta>0) AND order_id IS NOT NULL AND order_no<>''
        OR (kind IN ('issue','top_up') AND delta>0 OR kind IN ('freeze','unfreeze','extend') AND delta=0)
            AND order_id IS NULL AND operator_id>0)
);
ALTER TABLE public.gift_card_entries ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.gift_card_entries FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.gift_card_entries
    USING (project_id=NULLIF(current_setting('app.project_id',true),'')::uuid)
    WITH CHECK (project_id=NULLIF(current_setting('app.project_id',true),'')::uuid);
-- @phase idx
CREATE UNIQUE INDEX gift_card_one_charge ON public.gift_card_entries(project_id,order_id) WHERE kind='charge';
CREATE INDEX gift_card_entry_history ON public.gift_card_entries(project_id,site_id,card_id,create_time DESC);
CREATE INDEX gift_card_entry_settlement ON public.gift_card_entries(project_id,site_id,order_id) WHERE order_id IS NOT NULL;
-- @phase fk
ALTER TABLE public.gift_card_entries ADD FOREIGN KEY(project_id,site_id,card_id) REFERENCES public.gift_cards(project_id,site_id,id);
