-- S8.3.3b: tenant-bound incident workflow and freshness refresh. Lab only.
BEGIN;
DO $$ BEGIN
 IF (SELECT max(version) FROM nexvanta.schema_version) IS DISTINCT FROM 9 THEN RAISE EXCEPTION 'expected schema 9'; END IF;
END $$;
ALTER TABLE nexvanta.warning_incident ADD COLUMN revision int NOT NULL DEFAULT 0 CHECK(revision BETWEEN 0 AND 32),
 ADD COLUMN stage text NOT NULL DEFAULT 'proposed' CHECK(stage IN ('proposed','acknowledged','assigned','investigating','awaiting_reassessment')),
 ADD COLUMN assignee name, ADD COLUMN assignee_oid oid, ADD COLUMN action_at timestamptz, ADD COLUMN action_generation bigint,
 ADD CHECK ((stage IN ('proposed','acknowledged') AND assignee IS NULL AND assignee_oid IS NULL) OR
 (stage IN ('assigned','investigating','awaiting_reassessment') AND assignee IS NOT NULL AND assignee_oid IS NOT NULL)),
 ADD CHECK ((stage='awaiting_reassessment' AND action_at IS NOT NULL AND action_generation IS NOT NULL) OR
 (stage<>'awaiting_reassessment' AND action_at IS NULL AND action_generation IS NULL));
CREATE TABLE nexvanta.warning_workflow_audit (
 tenant_id uuid NOT NULL,device_id uuid NOT NULL,source_class text NOT NULL,rule text NOT NULL,
 revision int NOT NULL CHECK(revision BETWEEN 1 AND 32),actor name NOT NULL,actor_role text NOT NULL CHECK(actor_role IN ('manager','technician')),
 action text NOT NULL CHECK(action IN ('acknowledge','assign','start','record_action','resume')),
 old_stage text NOT NULL,new_stage text NOT NULL,assignee name,changed_at timestamptz NOT NULL,
 PRIMARY KEY(tenant_id,device_id,source_class,rule,revision),
 FOREIGN KEY(tenant_id,device_id,source_class,rule) REFERENCES nexvanta.warning_incident(tenant_id,device_id,source_class,rule)
);
ALTER TABLE nexvanta.warning_workflow_audit ENABLE ROW LEVEL SECURITY;
CREATE POLICY executor_workflow_audit ON nexvanta.warning_workflow_audit TO nexvanta_executor USING(true) WITH CHECK(true);
GRANT SELECT,INSERT ON nexvanta.warning_workflow_audit TO nexvanta_executor;
GRANT SELECT ON nexvanta.warning_workflow_audit TO nexvanta_manager;
CREATE POLICY tenant_workflow_audit ON nexvanta.warning_workflow_audit FOR SELECT TO nexvanta_manager
 USING(tenant_id=nexvanta.session_tenant() AND nexvanta.session_access()='manager');

-- Requeue only completed, enabled scopes whose report is at least 60s old.
-- Do not reset exhausted work or continuously increment outstanding generations.
CREATE INDEX diagnostic_report_refresh ON nexvanta.diagnostic_report(evaluated_at,tenant_id,device_id,source_class);
CREATE FUNCTION nexvanta.refresh_diagnostics() RETURNS integer
LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
DECLARE n int;
BEGIN
 WITH due AS (
 SELECT w.tenant_id,w.device_id,w.source_class FROM nexvanta.diagnostic_report r
 JOIN nexvanta.diagnostic_work w USING(tenant_id,device_id,source_class)
 JOIN nexvanta.endpoint e USING(tenant_id,device_id)
 WHERE e.enabled AND w.generation=w.completed_generation AND w.lease_token IS NULL
 AND r.generation=w.generation AND r.evaluated_at<=statement_timestamp()-interval '60 seconds'
 ORDER BY r.evaluated_at,w.tenant_id,w.device_id,w.source_class LIMIT 16 FOR UPDATE OF w SKIP LOCKED
 )
 UPDATE nexvanta.diagnostic_work w SET generation=w.generation+1,changed_at=clock_timestamp(),attempts=0
 FROM due WHERE (w.tenant_id,w.device_id,w.source_class)=(due.tenant_id,due.device_id,due.source_class);
 GET DIAGNOSTICS n=ROW_COUNT;RETURN n;
END $$;

CREATE FUNCTION nexvanta.diagnostic_review_state(p_enabled boolean,p_generation bigint,p_completed bigint,p_attempts int,p_lease_until timestamptz,p_report_generation bigint,p_evaluated timestamptz,p_now timestamptz)
RETURNS text LANGUAGE sql IMMUTABLE SECURITY INVOKER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
 SELECT CASE WHEN NOT p_enabled THEN 'device_disabled'
 WHEN p_generation>p_completed AND p_lease_until>p_now THEN 'evaluating'
 WHEN p_generation>p_completed AND p_attempts>=3 THEN 'evaluation_exhausted'
 WHEN p_generation>p_completed THEN 'evaluation_pending'
 WHEN p_report_generation IS DISTINCT FROM p_generation OR p_evaluated IS NULL THEN 'report_unavailable'
 WHEN p_evaluated>p_now OR p_evaluated<=p_now-interval '60 seconds' THEN 'report_stale'
 ELSE 'evaluated_recently' END
$$;
-- Fixed page of at most 50 scope summaries, including scopes with no incident.
-- Cursor uses device/source pair; no caller-supplied tenant, raw report or lease token.
CREATE FUNCTION nexvanta.review_diagnostic_queue(p_after_device uuid,p_after_class text)
RETURNS TABLE(device_id uuid,source_class text,generation bigint,completed_generation bigint,evaluated_at timestamptz,review_state text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
 SELECT w.device_id,w.source_class,w.generation,w.completed_generation,r.evaluated_at,
 nexvanta.diagnostic_review_state(e.enabled,w.generation,w.completed_generation,w.attempts,w.lease_until,r.generation,r.evaluated_at,statement_timestamp())
 FROM nexvanta.diagnostic_work w JOIN nexvanta.endpoint e USING(tenant_id,device_id)
 LEFT JOIN nexvanta.diagnostic_report r USING(tenant_id,device_id,source_class)
 WHERE w.tenant_id=nexvanta.session_tenant() AND nexvanta.session_access() IN ('manager','technician')
 AND ((p_after_device IS NULL AND p_after_class IS NULL) OR
 (p_after_device IS NOT NULL AND p_after_class IN ('native','synthetic') AND (w.device_id,w.source_class)>(p_after_device,p_after_class)))
 ORDER BY w.device_id,w.source_class LIMIT 50
$$;
CREATE FUNCTION nexvanta.review_warning_incidents(p_device uuid)
RETURNS TABLE(source_class text,rule text,stage text,revision int,assignee name,assignment_active boolean,opened_at timestamptz,
 last_qualifying_generation bigint,review_state text,current_signal text,reassessment text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
 WITH scoped AS (
 SELECT i.*,e.enabled,w.generation,w.completed_generation,w.attempts,w.lease_until,r.generation AS report_generation,r.evaluated_at,r.report,
 nexvanta.diagnostic_review_state(e.enabled,w.generation,w.completed_generation,w.attempts,w.lease_until,r.generation,r.evaluated_at,statement_timestamp()) AS state,
 CASE i.rule WHEN 'EW-RESTART' THEN 'system' WHEN 'EW-APP' THEN 'application' ELSE 'performance' END AS evidence_stream
 FROM nexvanta.warning_incident i JOIN nexvanta.endpoint e USING(tenant_id,device_id)
 JOIN nexvanta.diagnostic_work w USING(tenant_id,device_id,source_class)
 LEFT JOIN nexvanta.diagnostic_report r USING(tenant_id,device_id,source_class)
 WHERE i.tenant_id=nexvanta.session_tenant() AND i.device_id=p_device AND nexvanta.session_access() IN ('manager','technician')
 ), signals AS (
 SELECT s.*,CASE WHEN s.state<>'evaluated_recently' THEN 'unavailable'
 WHEN (s.report#>'{early_warnings,current_signals}') @> jsonb_build_array(jsonb_build_object('rule',s.rule)) THEN 'present_at_evaluation'
 WHEN (s.report#>'{early_warnings,coverage}') @> jsonb_build_array(jsonb_build_object('stream',s.evidence_stream,'status',s.source_class)) THEN 'no_signal_at_evaluation_unverified'
 ELSE 'evidence_unavailable' END AS signal_state
 FROM scoped s
 )
 SELECT s.source_class,s.rule,s.stage,s.revision,s.assignee,
 EXISTS(SELECT 1 FROM nexvanta.tenant_principal p JOIN pg_catalog.pg_roles g ON g.oid=p.role_oid AND g.rolname=p.role_name
 WHERE p.tenant_id=s.tenant_id AND p.role_oid=s.assignee_oid AND p.role_name=s.assignee AND p.enabled AND p.access_role='technician' AND pg_has_role(g.oid,'nexvanta_technician','MEMBER')),
 s.opened_at,s.last_qualifying_generation,s.state,s.signal_state,
 CASE WHEN s.stage<>'awaiting_reassessment' THEN 'not_requested'
 WHEN s.state<>'evaluated_recently' THEN 'evaluation_unavailable'
 WHEN s.report_generation<=s.action_generation OR s.evaluated_at<=s.action_at THEN 'awaiting_new_evaluation'
 WHEN NOT EXISTS(SELECT 1 FROM jsonb_array_elements(s.report->'evidence') v WHERE v->>'stream'=s.evidence_stream AND (v->>'collected_at')::timestamptz>s.action_at) THEN 'awaiting_post_action_evidence'
 WHEN s.signal_state='present_at_evaluation' THEN 'signal_persists'
 WHEN s.signal_state='no_signal_at_evaluation_unverified' THEN 'no_current_signal_unverified'
 ELSE 'evidence_unavailable' END
 FROM signals s ORDER BY s.source_class,s.rule LIMIT 8
$$;

CREATE FUNCTION nexvanta.transition_warning(p_device uuid,p_class text,p_rule text,p_revision int,p_action text,p_assignee name)
RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
DECLARE principal nexvanta.tenant_principal%ROWTYPE;target nexvanta.tenant_principal%ROWTYPE;
 i nexvanta.warning_incident%ROWTYPE;w nexvanta.diagnostic_work%ROWTYPE;enabled_now boolean;
 next_stage text;next_name name;next_oid oid;next_action_at timestamptz;next_action_gen bigint;stamp timestamptz;
BEGIN
 SELECT p.* INTO principal FROM nexvanta.tenant_principal p WHERE p.role_oid=(SELECT oid FROM pg_catalog.pg_roles WHERE rolname=session_user)
 AND p.role_name=session_user AND p.enabled AND p.access_role=nexvanta.session_access() AND p.access_role IN ('manager','technician') FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'incident operator required' USING ERRCODE='42501'; END IF;
 IF p_revision IS NULL OR p_revision<0 OR p_revision>=32 OR p_action IS NULL OR (p_action<>'assign' AND p_assignee IS NOT NULL) THEN RETURN false; END IF;
 SELECT e.enabled INTO enabled_now FROM nexvanta.endpoint e WHERE e.tenant_id=principal.tenant_id AND e.device_id=p_device FOR SHARE;
 IF NOT FOUND OR NOT enabled_now THEN RETURN false; END IF;
 SELECT x.* INTO w FROM nexvanta.diagnostic_work x WHERE (x.tenant_id,x.device_id,x.source_class)=(principal.tenant_id,p_device,p_class) FOR UPDATE;
 IF NOT FOUND THEN RETURN false; END IF;
 SELECT x.* INTO i FROM nexvanta.warning_incident x WHERE (x.tenant_id,x.device_id,x.source_class,x.rule)=(principal.tenant_id,p_device,p_class,p_rule) FOR UPDATE;
 IF NOT FOUND OR i.revision<>p_revision THEN RETURN false; END IF;
 next_name:=i.assignee;next_oid:=i.assignee_oid;stamp:=clock_timestamp();
 IF p_action='acknowledge' AND principal.access_role='manager' AND i.stage='proposed' THEN next_stage:='acknowledged';
 ELSIF p_action='assign' AND principal.access_role='manager' AND i.stage IN ('acknowledged','assigned','investigating','awaiting_reassessment') THEN
  SELECT p.* INTO target FROM nexvanta.tenant_principal p JOIN pg_catalog.pg_roles g ON g.oid=p.role_oid AND g.rolname=p.role_name
  WHERE p.tenant_id=principal.tenant_id AND p.role_name=p_assignee AND p.access_role='technician' AND p.enabled AND pg_has_role(g.oid,'nexvanta_technician','MEMBER') FOR SHARE OF p;
  IF NOT FOUND THEN RETURN false; END IF;
  next_stage:='assigned';next_name:=target.role_name;next_oid:=target.role_oid;
 ELSIF principal.access_role='technician' AND i.assignee=principal.role_name AND i.assignee_oid=principal.role_oid THEN
  IF p_action='start' AND i.stage='assigned' THEN next_stage:='investigating';
  ELSIF p_action='record_action' AND i.stage='investigating' THEN
   next_stage:='awaiting_reassessment';next_action_at:=stamp;next_action_gen:=w.generation;
   UPDATE nexvanta.diagnostic_work x SET generation=x.generation+1,changed_at=stamp,attempts=0
   WHERE (x.tenant_id,x.device_id,x.source_class)=(i.tenant_id,i.device_id,i.source_class);
  ELSIF p_action='resume' AND i.stage='awaiting_reassessment' THEN next_stage:='investigating';
  ELSE RETURN false; END IF;
 ELSE RETURN false; END IF;
 UPDATE nexvanta.warning_incident x SET revision=i.revision+1,stage=next_stage,assignee=next_name,assignee_oid=next_oid,action_at=next_action_at,action_generation=next_action_gen
 WHERE (x.tenant_id,x.device_id,x.source_class,x.rule)=(i.tenant_id,i.device_id,i.source_class,i.rule);
 INSERT INTO nexvanta.warning_workflow_audit(tenant_id,device_id,source_class,rule,revision,actor,actor_role,action,old_stage,new_stage,assignee,changed_at)
 VALUES(i.tenant_id,i.device_id,i.source_class,i.rule,i.revision+1,principal.role_name,principal.access_role,p_action,i.stage,next_stage,next_name,stamp);
 RETURN true;
END $$;
GRANT CREATE ON SCHEMA nexvanta TO nexvanta_executor;
ALTER FUNCTION nexvanta.refresh_diagnostics() OWNER TO nexvanta_executor;
ALTER FUNCTION nexvanta.diagnostic_review_state(boolean,bigint,bigint,int,timestamptz,bigint,timestamptz,timestamptz) OWNER TO nexvanta_executor;
ALTER FUNCTION nexvanta.review_diagnostic_queue(uuid,text) OWNER TO nexvanta_executor;
ALTER FUNCTION nexvanta.review_warning_incidents(uuid) OWNER TO nexvanta_executor;
ALTER FUNCTION nexvanta.transition_warning(uuid,text,text,int,text,name) OWNER TO nexvanta_executor;
REVOKE CREATE ON SCHEMA nexvanta FROM nexvanta_executor;
REVOKE ALL ON FUNCTION nexvanta.refresh_diagnostics(),nexvanta.diagnostic_review_state(boolean,bigint,bigint,int,timestamptz,bigint,timestamptz,timestamptz),nexvanta.review_diagnostic_queue(uuid,text),nexvanta.review_warning_incidents(uuid),nexvanta.transition_warning(uuid,text,text,int,text,name) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.refresh_diagnostics() TO nexvanta_evaluator;
GRANT EXECUTE ON FUNCTION nexvanta.review_diagnostic_queue(uuid,text),nexvanta.review_warning_incidents(uuid),nexvanta.transition_warning(uuid,text,text,int,text,name) TO nexvanta_manager,nexvanta_technician;
INSERT INTO nexvanta.schema_version(version) VALUES(10);
COMMIT;
