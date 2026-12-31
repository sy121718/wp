-- 基础对象：schema、扩展、触发器函数与初始化水位表。
-- 由 cmd/schema-split 生成；新增全局对象时改本文件。

CREATE SCHEMA IF NOT EXISTS ext_shared;

CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA ext_shared;

CREATE OR REPLACE FUNCTION public.fn_inventory_purchase_order_status_guard()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
DECLARE
    v_status text;
BEGIN
    -- 人工态（draft / exception / finished / cancelled）：不按明细行改判。
    -- 草稿改行不该自动变成「已下单」；异常中的单收货会被服务层拒绝，
    -- 行数据也就不会变 —— 推导在这里没有意义，只会把人的决定抹掉。
    IF NEW.status NOT IN ('ordered', 'partial', 'received') THEN
        RETURN NEW;
    END IF;

    SELECT CASE
               WHEN COUNT(*) = 0 THEN 'ordered'
               WHEN COUNT(*) FILTER (WHERE received_quantity < quantity) = 0 THEN 'received'
               WHEN COUNT(*) FILTER (WHERE received_quantity > 0) > 0 THEN 'partial'
               ELSE 'ordered'
           END
      INTO v_status
      FROM inventory_purchase_order_lines
     WHERE order_id = NEW.id;

    IF NEW.status IS DISTINCT FROM v_status THEN
        NEW.status := v_status;
    END IF;
    RETURN NEW;
END;
$function$;

CREATE OR REPLACE FUNCTION public.fn_inventory_purchase_order_status_sync()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
DECLARE
    v_order_id uuid;
    v_status   text;
BEGIN
    v_order_id := COALESCE(NEW.order_id, OLD.order_id);
    IF v_order_id IS NULL THEN
        RETURN NULL;
    END IF;

    SELECT CASE
               WHEN COUNT(*) = 0 THEN 'ordered'
               WHEN COUNT(*) FILTER (WHERE received_quantity < quantity) = 0 THEN 'received'
               WHEN COUNT(*) FILTER (WHERE received_quantity > 0) > 0 THEN 'partial'
               ELSE 'ordered'
           END
      INTO v_status
      FROM inventory_purchase_order_lines
     WHERE order_id = v_order_id;

    UPDATE inventory_purchase_orders
       SET status = v_status, update_time = now()
     WHERE id = v_order_id
       AND status IN ('ordered', 'partial', 'received')
       AND status IS DISTINCT FROM v_status;

    RETURN NULL;
END;
$function$;

CREATE OR REPLACE FUNCTION public.master_data_changes_append_only()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
    RAISE EXCEPTION 'master_data_changes is append-only: % is rejected', TG_OP;
END;
$function$;

-- 单据更正记录追加式守卫：版本行一旦写入，任何修改与删除都被拒绝。
CREATE OR REPLACE FUNCTION public.doc_corrections_append_only()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
    RAISE EXCEPTION 'doc_corrections is append-only: % is rejected', TG_OP;
END;
$function$;

-- 可冻结表防篡改守卫：行一旦冻结（frozen 判定由各表约定，通过 TG_ARGV[0] 给出冻结列名），
-- 对其 UPDATE / DELETE 一律拒绝；唯一放行条件是同一事务内已
--   SET LOCAL app.correction_id = '<doc_corrections.id>'
-- 且该 id 在 doc_corrections 中确有匹配 (doc_type, doc_id) 的版本行。
-- 这样即便绕过应用层直接发 SQL，没有先写版本行也改不动冻结单据。
CREATE OR REPLACE FUNCTION public.doc_freeze_guard()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
DECLARE
    correction_id text;
    doc_type_name text := TG_ARGV[0];
    row_id text;
    matched int;
    is_frozen boolean;
BEGIN
    IF TG_TABLE_NAME IS NULL OR doc_type_name IS NULL OR doc_type_name = '' THEN
        RAISE EXCEPTION 'doc_freeze_guard: 未配置单据类型';
    END IF;

    IF TG_OP = 'DELETE' THEN
        row_id := OLD.id::text;
        is_frozen := OLD.frozen_at IS NOT NULL;
    ELSE
        row_id := NEW.id::text;
        -- 冻结态一旦建立就不允许再变回未冻结：以旧行的冻结时刻为准。
        is_frozen := (OLD.frozen_at IS NOT NULL);
        IF NOT is_frozen THEN
            RETURN NEW;  -- 尚未冻结：正常放行。
        END IF;
    END IF;

    IF NOT is_frozen THEN
        RETURN COALESCE(NEW, OLD);
    END IF;

    -- 冻结行绝不允许物理删除：即使同事务设了 correction_id 也必须拒。
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'frozen row % % cannot be deleted', doc_type_name, row_id;
    END IF;

    -- 不允许把冻结列改回 NULL（实质解冻）。
    IF NEW.frozen_at IS NULL THEN
        RAISE EXCEPTION 'frozen row % % cannot be unfrozen', doc_type_name, row_id;
    END IF;

    correction_id := NULLIF(current_setting('app.correction_id', true), '');
    IF correction_id IS NULL OR correction_id = '' THEN
        RAISE EXCEPTION 'frozen % is immutable without a correction (doc_type=%)', row_id, doc_type_name;
    END IF;

    SELECT count(*) INTO matched
      FROM public.doc_corrections
     WHERE id = correction_id::uuid
       AND doc_type = doc_type_name
       AND doc_id = row_id;
    IF matched = 0 THEN
        RAISE EXCEPTION 'correction % does not match frozen % %', correction_id, doc_type_name, row_id;
    END IF;

    RETURN NEW;
END;
$function$;

CREATE SEQUENCE public.sys_baseline_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

CREATE TABLE public.sys_baseline (
    id bigint NOT NULL,
    version text NOT NULL,
    manifest_sha256 character(64) NOT NULL,
    applied_at timestamp with time zone DEFAULT now() NOT NULL,
    note text DEFAULT ''::text NOT NULL
);

ALTER SEQUENCE public.sys_baseline_id_seq OWNED BY public.sys_baseline.id;

ALTER TABLE ONLY public.sys_baseline ALTER COLUMN id SET DEFAULT nextval('public.sys_baseline_id_seq'::regclass);

ALTER TABLE ONLY public.sys_baseline
    ADD CONSTRAINT sys_baseline_pkey PRIMARY KEY (id);

-- 主体查证角色只读；安装需要能创建角色及转移函数属主的管理连接。
DO $be$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'businessentity_checker') THEN
        CREATE ROLE businessentity_checker NOLOGIN NOSUPERUSER NOBYPASSRLS NOINHERIT NOCREATEDB NOCREATEROLE NOREPLICATION;
    END IF;
    IF EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'businessentity_checker'
        AND (rolcanlogin OR rolsuper OR rolbypassrls OR rolinherit OR rolcreatedb OR rolcreaterole OR rolreplication))
        OR EXISTS (SELECT FROM pg_catalog.pg_auth_members WHERE roleid = 'businessentity_checker'::regrole OR member = 'businessentity_checker'::regrole) THEN
        RAISE EXCEPTION 'businessentity_checker must be isolated NOLOGIN NOSUPERUSER NOBYPASSRLS NOINHERIT without memberships';
    END IF;
END;
$be$;

CREATE FUNCTION public.be_subject() RETURNS uuid LANGUAGE plpgsql STABLE
SET search_path = pg_catalog, public AS $be$
BEGIN
    RETURN NULLIF(current_setting('app.subject_id', true), '')::uuid;
EXCEPTION WHEN invalid_text_representation THEN RETURN NULL;
END;
$be$;
CREATE FUNCTION public.be_actor() RETURNS bigint LANGUAGE plpgsql STABLE
SET search_path = pg_catalog, public AS $be$
DECLARE v bigint;
BEGIN
    v := NULLIF(current_setting('app.actor_id', true), '')::bigint;
    RETURN CASE WHEN v > 0 THEN v ELSE NULL END;
EXCEPTION WHEN invalid_text_representation OR numeric_value_out_of_range THEN RETURN NULL;
END;
$be$;
CREATE FUNCTION public.be_identity_guard() RETURNS trigger LANGUAGE plpgsql
SET search_path = pg_catalog, public AS $be$
DECLARE k text;
BEGIN
    IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'businessentity history cannot be deleted'; END IF;
    FOREACH k IN ARRAY TG_ARGV LOOP
        IF to_jsonb(OLD)->k IS DISTINCT FROM to_jsonb(NEW)->k THEN
            RAISE EXCEPTION 'businessentity identity column % is immutable', k;
        END IF;
    END LOOP;
    RETURN NEW;
END;
$be$;
REVOKE ALL ON FUNCTION public.be_subject(), public.be_actor(), public.be_identity_guard() FROM PUBLIC;
