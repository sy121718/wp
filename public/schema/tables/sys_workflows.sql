-- table: sys_workflows（持久化长周期工作流：租约代次、等待事件与终态）

-- 本表由 pkg/workflow 独占读写；它是进程级平台设施（不含 project_id / RLS），
-- 业务归属由调用方通过 input 承载。

-- @phase ddl
CREATE TABLE public.sys_workflows (
    id character varying(64) NOT NULL,
    name character varying(128) NOT NULL,
    status character varying(16) DEFAULT 'waiting'::character varying NOT NULL,
    lease_owner character varying(128) DEFAULT ''::character varying NOT NULL,
    lease_epoch bigint DEFAULT 0 NOT NULL,
    lease_until timestamp with time zone,
    input jsonb DEFAULT '{}'::jsonb NOT NULL,
    output jsonb DEFAULT '{}'::jsonb NOT NULL,
    wait_event character varying(128) DEFAULT ''::character varying NOT NULL,
    wait_until timestamp with time zone,
    last_error text DEFAULT ''::text NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL,
    update_time timestamp with time zone DEFAULT now() NOT NULL
);

-- @phase constr
ALTER TABLE ONLY public.sys_workflows
    ADD CONSTRAINT pk_sys_workflows PRIMARY KEY (id);

ALTER TABLE ONLY public.sys_workflows
    ADD CONSTRAINT ck_sys_workflows_status CHECK (status = ANY (ARRAY['running'::character varying, 'waiting'::character varying, 'completed'::character varying, 'failed'::character varying, 'timed_out'::character varying]));

ALTER TABLE ONLY public.sys_workflows
    ADD CONSTRAINT ck_sys_workflows_lease CHECK (lease_epoch >= 0);

-- @phase idx
-- 到期唤醒扫描：只关心 waiting 且已到期的行。
CREATE INDEX idx_sys_workflows_wait ON public.sys_workflows USING btree (wait_until) WHERE (status = 'waiting'::character varying);

-- 按定义名排列表。
CREATE INDEX idx_sys_workflows_name ON public.sys_workflows USING btree (name, create_time DESC);

-- @phase comment
COMMENT ON TABLE public.sys_workflows IS '持久化长周期工作流：状态与等待事件落库，进程重启后可继续';

COMMENT ON COLUMN public.sys_workflows.status IS 'waiting 待执行或等待事件 / running 执行中 / completed 成功 / failed 失败 / timed_out 等待超时';

COMMENT ON COLUMN public.sys_workflows.lease_epoch IS '租约代次：每次领取自增，写回必须匹配，旧 worker 的迟到写回被拒绝';

COMMENT ON COLUMN public.sys_workflows.wait_event IS '等待的事件键；sleep: 前缀表示定时睡眠而不是等待业务信号';

COMMENT ON COLUMN public.sys_workflows.wait_until IS '等待到期时刻：超时唤醒任务据此裁决继续或超时';
