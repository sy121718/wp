-- table: record_assignments（业务记录的多主体可见分配；记录可以同时分配给多个管理员与角色）

-- @phase pre
CREATE SEQUENCE public.record_assignments_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- @phase ddl
CREATE TABLE public.record_assignments (
    id bigint NOT NULL,
    module character varying(40) NOT NULL,
    record_id character varying(64) NOT NULL,
    subject_type character varying(16) NOT NULL,
    subject_key character varying(80) NOT NULL,
    create_by bigint DEFAULT 0 NOT NULL,
    create_time timestamp with time zone
);

ALTER SEQUENCE public.record_assignments_id_seq OWNED BY public.record_assignments.id;

ALTER TABLE ONLY public.record_assignments ALTER COLUMN id SET DEFAULT nextval('public.record_assignments_id_seq'::regclass);

-- @phase constr
ALTER TABLE ONLY public.record_assignments
    ADD CONSTRAINT record_assignments_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.record_assignments
    ADD CONSTRAINT uk_record_assignments UNIQUE (module, record_id, subject_type, subject_key);

-- @phase idx
CREATE INDEX idx_record_assignments_subject ON public.record_assignments USING btree (module, subject_type, subject_key);

CREATE INDEX idx_record_assignments_record ON public.record_assignments USING btree (module, record_id);

-- @phase comment
COMMENT ON TABLE public.record_assignments IS '业务记录可见分配：一条记录可分配给多个管理员与角色；只影响「我的」视图，不替代权限与角色数据范围';

COMMENT ON COLUMN public.record_assignments.module IS '业务模块标识（order / product / coupon / purchase / content_template / mail_campaign 等）';

COMMENT ON COLUMN public.record_assignments.record_id IS '模块内记录主键的字符串形式';

COMMENT ON COLUMN public.record_assignments.subject_type IS '主体类型：admin / role';

COMMENT ON COLUMN public.record_assignments.subject_key IS '管理员 id 或角色 code';
