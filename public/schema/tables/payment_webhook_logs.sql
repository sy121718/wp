-- @phase ddl
CREATE TABLE public.payment_webhook_logs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    channel_id uuid,
    driver character varying(32) DEFAULT '' NOT NULL,
    direction character varying(16) NOT NULL,
    order_no character varying(40) DEFAULT '' NOT NULL,
    provider_trade_no character varying(128) DEFAULT '' NOT NULL,
    verified boolean DEFAULT false NOT NULL,
    http_status integer DEFAULT 200 NOT NULL,
    headers_json jsonb DEFAULT '{}'::jsonb NOT NULL,
    payload_text text DEFAULT '' NOT NULL,
    error_message character varying(500) DEFAULT '' NOT NULL,
    latency_ms integer DEFAULT 0 NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE public.payment_webhook_logs ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.payment_webhook_logs FORCE ROW LEVEL SECURITY;
CREATE POLICY project_isolation ON public.payment_webhook_logs
    USING (project_id = NULLIF(current_setting('app.project_id', true), '')::uuid)
    WITH CHECK (project_id = NULLIF(current_setting('app.project_id', true), '')::uuid);

CREATE TRIGGER trg_payment_webhook_logs_append_only
    BEFORE UPDATE OR DELETE ON public.payment_webhook_logs
    FOR EACH ROW EXECUTE FUNCTION public.master_data_changes_append_only();

-- @phase constr
ALTER TABLE public.payment_webhook_logs
    ADD CONSTRAINT payment_webhook_logs_pkey PRIMARY KEY (id),
    ADD CONSTRAINT ck_payment_webhook_dir CHECK (direction IN ('webhook', 'return', 'external_report', 'outbound_api')),
    ADD CONSTRAINT ck_payment_webhook_payload_size CHECK (octet_length(payload_text) <= 32768);

-- @phase idx
CREATE INDEX idx_payment_webhook_time ON public.payment_webhook_logs (project_id, create_time DESC);
CREATE INDEX idx_payment_webhook_order ON public.payment_webhook_logs (project_id, order_no);

-- @phase comment
COMMENT ON TABLE public.payment_webhook_logs IS '回调、回跳及网关交互的脱敏只追加日志';
