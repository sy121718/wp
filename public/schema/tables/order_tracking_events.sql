-- @phase ddl
CREATE TABLE public.order_tracking_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id uuid NOT NULL,
    order_id bigint NOT NULL,
    source_kind text NOT NULL CHECK (source_kind IN ('shipment', 'package')),
    source_id uuid NOT NULL,
    tracking_no text NOT NULL CHECK (tracking_no <> ''),
    carrier_name text NOT NULL,
    occurred_at timestamptz NOT NULL,
    status text NOT NULL CHECK (status IN ('picked_up','in_transit','out_for_delivery','delivered','exception','returned')),
    location text NOT NULL,
    detail text NOT NULL,
    operator_id bigint NOT NULL CHECK (operator_id > 0),
    create_time timestamptz DEFAULT now() NOT NULL,
    UNIQUE (project_id, source_kind, source_id, occurred_at)
);
ALTER TABLE public.order_tracking_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.order_tracking_events FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.order_tracking_events
    USING (project_id = NULLIF(current_setting('app.project_id',true),'')::uuid)
    WITH CHECK (project_id = NULLIF(current_setting('app.project_id',true),'')::uuid);

-- @phase idx
CREATE INDEX idx_order_tracking_events_order ON public.order_tracking_events(project_id, order_id, occurred_at DESC);

-- @phase fk
ALTER TABLE ONLY public.order_tracking_events
    ADD CONSTRAINT order_tracking_events_order_fk FOREIGN KEY (project_id, order_id) REFERENCES public.orders(project_id, id);
