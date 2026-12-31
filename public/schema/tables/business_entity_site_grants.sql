-- @phase ddl
CREATE TABLE public.business_entity_site_grants (
    subject_id uuid NOT NULL, admin_id bigint NOT NULL, project_id uuid NOT NULL, site_id uuid NOT NULL,
    capability text NOT NULL CHECK (capability IN ('view','edit','launch','stock')),
    status text NOT NULL CHECK (status IN ('active','revoked')), revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    create_by bigint NOT NULL,
    update_by bigint NOT NULL,
    reason text NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 64),
    create_time timestamptz NOT NULL,
    update_time timestamptz NOT NULL
);
ALTER TABLE public.business_entity_site_grants ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.business_entity_site_grants FORCE ROW LEVEL SECURITY;
CREATE TRIGGER be_identity BEFORE UPDATE OR DELETE ON public.business_entity_site_grants
    FOR EACH ROW EXECUTE FUNCTION public.be_identity_guard('subject_id','admin_id','project_id','site_id','capability');

-- @phase constr
ALTER TABLE public.business_entity_site_grants ADD PRIMARY KEY (subject_id,admin_id,site_id,capability);

-- @phase fk
ALTER TABLE public.business_entity_site_grants ADD FOREIGN KEY (subject_id,admin_id) REFERENCES public.business_entity_members(subject_id,admin_id) ON DELETE RESTRICT;
ALTER TABLE public.business_entity_site_grants ADD FOREIGN KEY (subject_id,project_id) REFERENCES public.business_entity_projects(subject_id,project_id) ON DELETE RESTRICT;
ALTER TABLE public.business_entity_site_grants ADD FOREIGN KEY (site_id,project_id) REFERENCES public.sites(id,project_id) ON DELETE RESTRICT;

-- @phase comment
GRANT USAGE ON SCHEMA public TO businessentity_checker;
GRANT CREATE ON SCHEMA public TO businessentity_checker;
GRANT SELECT (id,status,is_admin) ON public.sys_admin TO businessentity_checker;
GRANT SELECT ON public.business_entities TO businessentity_checker;
GRANT SELECT ON public.business_entity_members TO businessentity_checker;
GRANT SELECT ON public.business_entity_projects TO businessentity_checker;
GRANT SELECT ON public.business_entity_resource_grants TO businessentity_checker;
GRANT SELECT ON public.business_entity_site_grants TO businessentity_checker;
CREATE FUNCTION public.be_is_active_admin(actor bigint, require_super boolean) RETURNS boolean LANGUAGE sql STABLE SECURITY DEFINER
SET search_path = pg_catalog, public AS $be$ SELECT COALESCE($1 = public.be_actor() AND EXISTS (SELECT FROM public.sys_admin WHERE id=$1 AND status=1 AND (NOT $2 OR is_admin=1)),false); $be$;
CREATE FUNCTION public.be_member(subject uuid, actor bigint) RETURNS boolean LANGUAGE sql STABLE SECURITY DEFINER
SET search_path = pg_catalog, public AS $be$ SELECT COALESCE($1=public.be_subject() AND $2=public.be_actor() AND public.be_is_active_admin($2,false) AND EXISTS (SELECT FROM public.business_entities e JOIN public.business_entity_members m ON m.subject_id=e.id WHERE e.id=$1 AND e.status='active' AND m.admin_id=$2 AND m.status='active'),false); $be$;
CREATE FUNCTION public.be_govern(subject uuid, actor bigint) RETURNS boolean LANGUAGE sql STABLE SECURITY DEFINER
SET search_path = pg_catalog, public AS $be$ SELECT COALESCE($1=public.be_subject() AND $2=public.be_actor() AND current_setting('app.subject_governance',true)=$2::text AND public.be_is_active_admin($2,true),false); $be$;
CREATE FUNCTION public.be_resource(subject uuid, actor bigint, kind text, key text, capability text) RETURNS boolean LANGUAGE sql STABLE SECURITY DEFINER
SET search_path = pg_catalog, public AS $be$ SELECT COALESCE(public.be_member($1,$2) AND EXISTS (SELECT FROM public.business_entity_resource_grants g WHERE g.subject_id=$1 AND g.admin_id=$2 AND g.resource_kind=$3 AND g.resource_key=$4 AND g.capability=$5 AND g.status='active'),false); $be$;
CREATE FUNCTION public.be_site(subject uuid, actor bigint, project uuid, site uuid, capability text) RETURNS boolean LANGUAGE sql STABLE SECURITY DEFINER
SET search_path = pg_catalog, public AS $be$ SELECT COALESCE(public.be_member($1,$2) AND EXISTS (SELECT FROM public.business_entity_site_grants g JOIN public.business_entity_projects p ON p.subject_id=g.subject_id AND p.project_id=g.project_id WHERE g.subject_id=$1 AND g.admin_id=$2 AND g.project_id=$3 AND g.site_id=$4 AND g.capability=$5 AND g.status='active'),false); $be$;
-- 固定锁域种子；所有治理写与普通授权作用域共用，碰撞仅保守串行。
CREATE FUNCTION public.be_lock_scope(subject uuid, actor bigint) RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER
SET search_path = pg_catalog, public AS $be$
BEGIN
    IF NOT (public.be_member(subject,actor) OR public.be_govern(subject,actor)) THEN
        RETURN false;
    END IF;
    PERFORM pg_catalog.pg_advisory_xact_lock(pg_catalog.hashtextextended(subject::text, 7640891576956012809));
    RETURN public.be_member(subject,actor) OR public.be_govern(subject,actor);
END;
$be$;
ALTER FUNCTION public.be_lock_scope(uuid,bigint) OWNER TO businessentity_checker;
REVOKE ALL ON FUNCTION public.be_lock_scope(uuid,bigint) FROM PUBLIC;
ALTER FUNCTION public.be_subject() OWNER TO businessentity_checker;
REVOKE ALL ON FUNCTION public.be_subject() FROM PUBLIC;
ALTER FUNCTION public.be_actor() OWNER TO businessentity_checker;
REVOKE ALL ON FUNCTION public.be_actor() FROM PUBLIC;
ALTER FUNCTION public.be_is_active_admin(bigint, boolean) OWNER TO businessentity_checker;
REVOKE ALL ON FUNCTION public.be_is_active_admin(bigint, boolean) FROM PUBLIC;
ALTER FUNCTION public.be_member(uuid, bigint) OWNER TO businessentity_checker;
REVOKE ALL ON FUNCTION public.be_member(uuid, bigint) FROM PUBLIC;
ALTER FUNCTION public.be_govern(uuid, bigint) OWNER TO businessentity_checker;
REVOKE ALL ON FUNCTION public.be_govern(uuid, bigint) FROM PUBLIC;
ALTER FUNCTION public.be_resource(uuid, bigint, text, text, text) OWNER TO businessentity_checker;
REVOKE ALL ON FUNCTION public.be_resource(uuid, bigint, text, text, text) FROM PUBLIC;
ALTER FUNCTION public.be_site(uuid, bigint, uuid, uuid, text) OWNER TO businessentity_checker;
REVOKE ALL ON FUNCTION public.be_site(uuid, bigint, uuid, uuid, text) FROM PUBLIC;
REVOKE CREATE ON SCHEMA public FROM businessentity_checker;
CREATE POLICY be_read ON public.business_entities FOR SELECT USING (CASE WHEN current_user='businessentity_checker' THEN true ELSE (public.be_member(id,public.be_actor()) OR public.be_govern(id,public.be_actor()) OR (public.be_is_active_admin(public.be_actor(),true) AND current_setting('app.subject_governance',true)=public.be_actor()::text)) END);
CREATE POLICY be_insert ON public.business_entities FOR INSERT WITH CHECK (CASE WHEN current_user='businessentity_checker' THEN false ELSE public.be_govern(id,public.be_actor()) END);
CREATE POLICY be_update ON public.business_entities FOR UPDATE USING (CASE WHEN current_user='businessentity_checker' THEN false ELSE public.be_govern(id,public.be_actor()) END) WITH CHECK (CASE WHEN current_user='businessentity_checker' THEN false ELSE public.be_govern(id,public.be_actor()) END);
CREATE POLICY be_read ON public.business_entity_members FOR SELECT USING (CASE WHEN current_user='businessentity_checker' THEN true ELSE ((public.be_member(subject_id,public.be_actor()) AND admin_id=public.be_actor()) OR public.be_govern(subject_id,public.be_actor())) END);
CREATE POLICY be_insert ON public.business_entity_members FOR INSERT WITH CHECK (CASE WHEN current_user='businessentity_checker' THEN false ELSE public.be_govern(subject_id,public.be_actor()) END);
CREATE POLICY be_update ON public.business_entity_members FOR UPDATE USING (CASE WHEN current_user='businessentity_checker' THEN false ELSE public.be_govern(subject_id,public.be_actor()) END) WITH CHECK (CASE WHEN current_user='businessentity_checker' THEN false ELSE public.be_govern(subject_id,public.be_actor()) END);
CREATE POLICY be_read ON public.business_entity_projects FOR SELECT USING (CASE WHEN current_user='businessentity_checker' THEN true ELSE (public.be_member(subject_id,public.be_actor()) OR public.be_govern(subject_id,public.be_actor())) END);
CREATE POLICY be_insert ON public.business_entity_projects FOR INSERT WITH CHECK (CASE WHEN current_user='businessentity_checker' THEN false ELSE public.be_govern(subject_id,public.be_actor()) END);
CREATE POLICY be_update ON public.business_entity_projects FOR UPDATE USING (CASE WHEN current_user='businessentity_checker' THEN false ELSE public.be_govern(subject_id,public.be_actor()) END) WITH CHECK (CASE WHEN current_user='businessentity_checker' THEN false ELSE public.be_govern(subject_id,public.be_actor()) END);
CREATE POLICY be_read ON public.business_entity_resource_grants FOR SELECT USING (CASE WHEN current_user='businessentity_checker' THEN true ELSE ((public.be_member(subject_id,public.be_actor()) AND admin_id=public.be_actor()) OR public.be_govern(subject_id,public.be_actor())) END);
CREATE POLICY be_insert ON public.business_entity_resource_grants FOR INSERT WITH CHECK (CASE WHEN current_user='businessentity_checker' THEN false ELSE public.be_govern(subject_id,public.be_actor()) END);
CREATE POLICY be_update ON public.business_entity_resource_grants FOR UPDATE USING (CASE WHEN current_user='businessentity_checker' THEN false ELSE public.be_govern(subject_id,public.be_actor()) END) WITH CHECK (CASE WHEN current_user='businessentity_checker' THEN false ELSE public.be_govern(subject_id,public.be_actor()) END);
CREATE POLICY be_read ON public.business_entity_site_grants FOR SELECT USING (CASE WHEN current_user='businessentity_checker' THEN true ELSE ((public.be_member(subject_id,public.be_actor()) AND admin_id=public.be_actor()) OR public.be_govern(subject_id,public.be_actor())) END);
CREATE POLICY be_insert ON public.business_entity_site_grants FOR INSERT WITH CHECK (CASE WHEN current_user='businessentity_checker' THEN false ELSE public.be_govern(subject_id,public.be_actor()) END);
CREATE POLICY be_update ON public.business_entity_site_grants FOR UPDATE USING (CASE WHEN current_user='businessentity_checker' THEN false ELSE public.be_govern(subject_id,public.be_actor()) END) WITH CHECK (CASE WHEN current_user='businessentity_checker' THEN false ELSE public.be_govern(subject_id,public.be_actor()) END);

-- 同名角色或默认授权若携带额外权限，安装必须失败，不把历史配置当先例。
DO $be$
BEGIN
    IF EXISTS (SELECT FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid=c.relnamespace
        WHERE n.nspname='public' AND c.relkind IN ('r','p','v','m','f') AND
        (has_table_privilege('businessentity_checker',c.oid,'INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER')
         OR has_any_column_privilege('businessentity_checker',c.oid,'INSERT,UPDATE,REFERENCES')
         OR (c.relname NOT IN ('business_entities','business_entity_members','business_entity_projects','business_entity_resource_grants','business_entity_site_grants')
             AND has_table_privilege('businessentity_checker',c.oid,'SELECT'))))
        OR EXISTS (SELECT FROM pg_catalog.pg_attribute a WHERE a.attrelid='public.sys_admin'::regclass
            AND a.attnum>0 AND NOT a.attisdropped AND a.attname NOT IN ('id','status','is_admin')
            AND has_column_privilege('businessentity_checker',a.attrelid,a.attnum,'SELECT')) THEN
        RAISE EXCEPTION 'businessentity_checker has unexpected table or DML privileges';
    END IF;
END;
$be$;
