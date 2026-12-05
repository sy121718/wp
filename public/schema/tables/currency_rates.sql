-- table: currency_rates（由 cmd/schema-split 生成；改结构直接改本文件）

-- @phase pre
CREATE SEQUENCE public.currency_rates_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- @phase ddl
-- 追加式汇率：同一币对保留全部历史，取「effective_at <= 某时刻」的最新一条。
-- 不做覆盖写 —— 已成交单据冻结的是当时汇率，覆盖会篡改历史口径。
CREATE TABLE public.currency_rates (
    id bigint NOT NULL,
    project_id uuid,
    base_code text NOT NULL,
    quote_code text NOT NULL,
    rate numeric(18,8) NOT NULL,
    effective_at timestamp with time zone DEFAULT now() NOT NULL,
    source text DEFAULT 'manual'::text NOT NULL,
    sync_day date,
    operator_id text DEFAULT ''::text NOT NULL,
    operator_name text DEFAULT ''::text NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT ck_currency_rates_code CHECK (((btrim(base_code) <> ''::text) AND (btrim(quote_code) <> ''::text))),
    CONSTRAINT ck_currency_rates_rate CHECK ((rate > (0)::numeric)),
    CONSTRAINT ck_currency_rates_source CHECK ((source = ANY (ARRAY['manual'::text, 'auto'::text])))
);

CREATE TRIGGER trg_currency_rates_append_only BEFORE DELETE OR UPDATE ON public.currency_rates FOR EACH ROW EXECUTE FUNCTION public.master_data_changes_append_only();

ALTER SEQUENCE public.currency_rates_id_seq OWNED BY public.currency_rates.id;

ALTER TABLE ONLY public.currency_rates ALTER COLUMN id SET DEFAULT nextval('public.currency_rates_id_seq'::regclass);

-- 工程隔离：project_id 可空，NULL 表示全站共享汇率（见列注释）；
-- 用「全局行逃生」谓词，只把将来按工程落地的汇率行锁进本工程（同 inventory_change_reasons.sql:36 写法）。
ALTER TABLE ONLY public.currency_rates FORCE ROW LEVEL SECURITY;

ALTER TABLE public.currency_rates ENABLE ROW LEVEL SECURITY;

CREATE POLICY project_isolation ON public.currency_rates USING (((project_id IS NULL) OR (project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid))) WITH CHECK (((project_id IS NULL) OR (project_id = (NULLIF(current_setting('app.project_id'::text, true), ''::text))::uuid)));

-- @phase constr
ALTER TABLE ONLY public.currency_rates
    ADD CONSTRAINT currency_rates_pkey PRIMARY KEY (id);

-- @phase idx
-- 取价查询：按币对取 effective_at 最新
CREATE INDEX idx_currency_rates_pair_at ON public.currency_rates USING btree (upper(base_code), upper(quote_code), effective_at DESC);

-- 自动同步当日幂等：同币对 / 同源 / 同同步日只允许一条
CREATE UNIQUE INDEX uq_currency_rates_sync_day ON public.currency_rates USING btree (upper(base_code), upper(quote_code), source, sync_day) WHERE (sync_day IS NOT NULL);

-- @phase comment
COMMENT ON TABLE public.currency_rates IS '汇率（追加式：同一币对保留全部历史，取 effective_at 最新一条；禁止 UPDATE / DELETE）';

COMMENT ON COLUMN public.currency_rates.effective_at IS '生效时刻：取价时找 effective_at <= 目标时刻 的最新一条';

COMMENT ON COLUMN public.currency_rates.sync_day IS '自动同步的同步日（本地日期）；手工录入为 NULL。配合 (币对, source, sync_day) 部分唯一索引实现同日幂等';

COMMENT ON COLUMN public.currency_rates.source IS 'manual 手工录入 / auto 自动同步';

COMMENT ON COLUMN public.currency_rates.project_id IS '工程（可空：NULL = 全局汇率；当前为全局汇率，保留列以便将来按工程隔离）';
