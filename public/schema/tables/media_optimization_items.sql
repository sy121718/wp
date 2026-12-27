-- table: media_optimization_items（媒体优化逐文件事实）
-- @phase ddl
CREATE TABLE public.media_optimization_items(
 id uuid PRIMARY KEY,
 job_id uuid NOT NULL,
 attachment_id bigint NOT NULL,
 source_generation integer NOT NULL,
 source_key text NOT NULL,
 source_digest text NOT NULL,
 source_bytes bigint NOT NULL CHECK(source_bytes>0),
 source_width integer NOT NULL,
 source_height integer NOT NULL,
 state text NOT NULL CHECK(state IN ('pending','processing','ready','failed','stale','cancelled')),
 claim_token uuid,
 claim_version integer,
 lease_until timestamptz,
 output_key text NOT NULL DEFAULT '',
 output_bytes bigint NOT NULL DEFAULT 0 CHECK(output_bytes>=0),
 output_width integer NOT NULL DEFAULT 0,
 output_height integer NOT NULL DEFAULT 0,
 reused boolean NOT NULL DEFAULT false,
 failure_kind text NOT NULL DEFAULT '',
 create_time timestamptz NOT NULL DEFAULT now(),
 update_time timestamptz NOT NULL DEFAULT now(),
 UNIQUE(job_id,attachment_id)
);
-- @phase fk
ALTER TABLE public.media_optimization_items ADD CONSTRAINT media_optimization_items_job_fkey FOREIGN KEY(job_id)REFERENCES public.media_optimization_jobs(id) ON DELETE CASCADE;
-- @phase idx
CREATE INDEX idx_media_optimization_items_claim ON public.media_optimization_items(state,lease_until,create_time);
