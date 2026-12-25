-- table: ai_task_event（AI 任务单调序号事件流：SSE 断点补发依据）

-- @phase pre
CREATE SEQUENCE public.ai_task_event_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

-- @phase ddl
CREATE TABLE public.ai_task_event (
    id bigint NOT NULL,
    task_id uuid NOT NULL,
    seq bigint NOT NULL,
    event_kind character varying(64) NOT NULL,
    step_uid character varying(64) DEFAULT ''::character varying NOT NULL,
    plan_version integer DEFAULT 1 NOT NULL,
    payload_json jsonb DEFAULT '{}'::jsonb NOT NULL,
    sensitive_ref character varying(128) DEFAULT ''::character varying NOT NULL,
    create_time timestamp with time zone DEFAULT now() NOT NULL
);

ALTER SEQUENCE public.ai_task_event_id_seq OWNED BY public.ai_task_event.id;
ALTER TABLE ONLY public.ai_task_event ALTER COLUMN id SET DEFAULT nextval('public.ai_task_event_id_seq'::regclass);

-- @phase constr
ALTER TABLE ONLY public.ai_task_event
    ADD CONSTRAINT ai_task_event_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.ai_task_event
    ADD CONSTRAINT uq_ai_task_event_seq UNIQUE (task_id, seq);

-- @phase idx
CREATE INDEX idx_ai_task_event_task_seq ON public.ai_task_event USING btree (task_id, seq);

-- @phase fk
ALTER TABLE ONLY public.ai_task_event
    ADD CONSTRAINT fk_ai_task_event_task FOREIGN KEY (task_id) REFERENCES public.ai_task(id) ON DELETE CASCADE;

-- @phase comment
COMMENT ON TABLE public.ai_task_event IS 'AI 任务单调序号事件流：支持 SSE afterSeq/Last-Event-ID 补发去重与不可变/敏感载荷分离';
