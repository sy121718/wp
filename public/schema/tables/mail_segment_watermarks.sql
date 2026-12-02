-- table: mail_segment_watermarks（分群加入水印：定时扫描按 contact id 增量评估，触发 segment_joined）

-- @phase ddl
CREATE TABLE public.mail_segment_watermarks (
    segment_id bigint NOT NULL,
    last_contact_id bigint DEFAULT 0 NOT NULL,
    update_time timestamp with time zone
);

-- @phase constr
ALTER TABLE ONLY public.mail_segment_watermarks
    ADD CONSTRAINT mail_segment_watermarks_pkey PRIMARY KEY (segment_id);

-- @phase comment
COMMENT ON TABLE public.mail_segment_watermarks IS '分群新增成员扫描水位：任务按 contact id 增量评估条件树，命中即触发 segment_joined 自动化';

COMMENT ON COLUMN public.mail_segment_watermarks.last_contact_id IS '上次扫描到的联系人 id 上界，下一轮只评估 id 更大的联系人';
