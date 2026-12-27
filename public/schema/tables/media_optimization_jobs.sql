-- table: media_optimization_jobs（媒体优化批次）
-- @phase ddl
CREATE TABLE public.media_optimization_jobs(
 id uuid PRIMARY KEY,
 state text NOT NULL CHECK(state IN ('queued','running','paused','completed','cancelled')),
 version integer NOT NULL DEFAULT 1 CHECK(version>0),
 variant_type text NOT NULL CHECK(variant_type IN ('thumb','small','medium','full','webp')),
 operator_id bigint NOT NULL,
 create_time timestamptz NOT NULL DEFAULT now(),
 update_time timestamptz NOT NULL DEFAULT now()
);
-- @phase idx
CREATE INDEX idx_media_optimization_jobs_active ON public.media_optimization_jobs(state,create_time);
