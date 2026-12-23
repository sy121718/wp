-- table: api_idempotency（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase pre
CREATE SEQUENCE public.api_idempotency_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- @phase ddl
CREATE TABLE public.api_idempotency (
    id bigint NOT NULL,
    actor bigint DEFAULT 0 NOT NULL,
    method character varying(12) NOT NULL,
    route_pattern text NOT NULL,
    idem_key text NOT NULL,
    request_hash character(64) NOT NULL,
    status_code integer DEFAULT 200 NOT NULL,
    response_body jsonb,
    create_time timestamp with time zone DEFAULT now() NOT NULL
);

ALTER SEQUENCE public.api_idempotency_id_seq OWNED BY public.api_idempotency.id;

ALTER TABLE ONLY public.api_idempotency ALTER COLUMN id SET DEFAULT nextval('public.api_idempotency_id_seq'::regclass);

-- 唯一索引：同一 (actor, method, route_pattern, idem_key) 只能有一条幂等记录；
-- 同 key 同摘要回放、同 key 异摘要 409 均据此判定。
CREATE UNIQUE INDEX uq_api_idempotency_key ON public.api_idempotency USING btree (actor, method, route_pattern, idem_key);

-- @phase constr
ALTER TABLE ONLY public.api_idempotency
    ADD CONSTRAINT api_idempotency_pkey PRIMARY KEY (id);

-- @phase idx
CREATE INDEX idx_api_idempotency_create ON public.api_idempotency USING btree (create_time);

-- @phase comment
COMMENT ON TABLE public.api_idempotency IS 'Open API v1 写请求幂等台账：同 key 同摘要回放、同 key 异摘要 409；终态保留 24h，未确认记录不自动清理';

COMMENT ON COLUMN public.api_idempotency.actor IS '调用者（令牌归属后台账号 id；0 = 无主体）';

COMMENT ON COLUMN public.api_idempotency.method IS 'HTTP 方法（大写）';

COMMENT ON COLUMN public.api_idempotency.route_pattern IS '命中的路由模式（路径参数以占位符表示）';

COMMENT ON COLUMN public.api_idempotency.idem_key IS '令牌 ID、工程范围与 Idempotency-Key 的 SHA-256 摘要';

COMMENT ON COLUMN public.api_idempotency.request_hash IS '实际路径、查询串、内容类型与请求体的 SHA-256（十六进制 64 位），用于判定同 key 是否同一意图';

COMMENT ON COLUMN public.api_idempotency.status_code IS '0 为执行中或待核对，2xx 或非超时 4xx 记录实际响应，不推断业务提交结果';

COMMENT ON COLUMN public.api_idempotency.response_body IS '已完成的 JSON 响应，过大或无正文时为空';
