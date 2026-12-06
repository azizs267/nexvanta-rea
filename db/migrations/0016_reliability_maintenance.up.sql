-- S8.4.3b: strengthen warning maintenance to S6 observation-window parity.
BEGIN;
DO $$ BEGIN
 IF (SELECT max(version) FROM nexvanta.schema_version) IS DISTINCT FROM 15 THEN RAISE EXCEPTION 'expected schema 15'; END IF;
END $$;
ALTER TABLE nexvanta.warning_incident ADD COLUMN action_receipt uuid,
 ADD FOREIGN KEY(tenant_id,action_receipt) REFERENCES nexvanta.telemetry_inbox(tenant_id,receipt_id),
 ADD CHECK(action_receipt IS NULL OR stage='awaiting_reassessment');
ALTER TABLE nexvanta.warning_workflow_audit ADD COLUMN baseline_generation bigint, ADD COLUMN baseline_receipt uuid,
 ADD FOREIGN KEY(tenant_id,baseline_receipt) REFERENCES nexvanta.telemetry_inbox(tenant_id,receipt_id),
 ADD CHECK((baseline_generation IS NULL AND baseline_receipt IS NULL) OR (action='record_action' AND baseline_generation IS NOT NULL AND baseline_receipt IS NOT NULL));
-- Old action records intentionally remain without a fabricated baseline.
CREATE FUNCTION nexvanta.warning_action_baselines(p_tenant uuid,p_device uuid,p_class text)
RETURNS TABLE(rule text,revision int,action_at timestamptz,action_generation bigint,baseline_receipt uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
 SELECT i.rule,i.revision,i.action_at,i.action_generation,i.action_receipt
 FROM nexvanta.warning_incident i JOIN nexvanta.endpoint e USING(tenant_id,device_id)
 WHERE e.enabled AND i.tenant_id=p_tenant AND i.device_id=p_device AND i.source_class=p_class
 AND i.stage='awaiting_reassessment' AND i.action_receipt IS NOT NULL ORDER BY i.rule LIMIT 4
$$;
CREATE OR REPLACE FUNCTION nexvanta.transition_warning(p_device uuid,p_class text,p_rule text,p_revision int,p_action text,p_assignee name)
RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
DECLARE principal nexvanta.tenant_principal%ROWTYPE;target nexvanta.tenant_principal%ROWTYPE;
 i nexvanta.warning_incident%ROWTYPE;w nexvanta.diagnostic_work%ROWTYPE;enabled_now boolean;r nexvanta.diagnostic_report%ROWTYPE;baseline uuid;stream_name text;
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
   SELECT x.* INTO r FROM nexvanta.diagnostic_report x WHERE (x.tenant_id,x.device_id,x.source_class)=(i.tenant_id,i.device_id,i.source_class);
   IF NOT FOUND OR nexvanta.diagnostic_review_state(enabled_now,w.generation,w.completed_generation,w.attempts,w.lease_until,r.generation,r.evaluated_at,stamp)<>'evaluated_recently'
   OR NOT coalesce((r.report#>'{early_warnings,current_signals}') @> jsonb_build_array(jsonb_build_object('rule',i.rule,'source_class',i.source_class)),false) THEN RETURN false; END IF;
   stream_name:=CASE i.rule WHEN 'EW-RESTART' THEN 'system' WHEN 'EW-APP' THEN 'application' ELSE 'performance' END;
   SELECT (v->>'receipt_id')::uuid INTO baseline FROM jsonb_array_elements(r.report->'evidence') v WHERE v->>'stream'=stream_name;
   IF baseline IS NULL OR NOT EXISTS(SELECT 1 FROM nexvanta.telemetry_inbox b WHERE b.tenant_id=i.tenant_id AND b.device_id=i.device_id AND b.receipt_id=baseline AND b.stream=stream_name) THEN RETURN false; END IF;
   next_stage:='awaiting_reassessment';next_action_at:=stamp;next_action_gen:=w.generation;
   UPDATE nexvanta.diagnostic_work x SET generation=x.generation+1,changed_at=stamp,attempts=0
   WHERE (x.tenant_id,x.device_id,x.source_class)=(i.tenant_id,i.device_id,i.source_class);
  ELSIF p_action='resume' AND i.stage='awaiting_reassessment' THEN next_stage:='investigating';
  ELSE RETURN false; END IF;
 ELSE RETURN false; END IF;
 UPDATE nexvanta.warning_incident x SET revision=i.revision+1,stage=next_stage,assignee=next_name,assignee_oid=next_oid,action_at=next_action_at,action_generation=next_action_gen,action_receipt=baseline
 WHERE (x.tenant_id,x.device_id,x.source_class,x.rule)=(i.tenant_id,i.device_id,i.source_class,i.rule);
 INSERT INTO nexvanta.warning_workflow_audit(tenant_id,device_id,source_class,rule,revision,actor,actor_role,action,old_stage,new_stage,assignee,changed_at,baseline_generation,baseline_receipt)
 VALUES(i.tenant_id,i.device_id,i.source_class,i.rule,i.revision+1,principal.role_name,principal.access_role,p_action,i.stage,next_stage,next_name,stamp,next_action_gen,baseline);
 RETURN true;
END $$;

CREATE OR REPLACE FUNCTION nexvanta.review_warning_incidents(p_device uuid)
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
 WHEN s.action_receipt IS NULL THEN 'legacy_baseline_unavailable'
 ELSE coalesce((SELECT CASE WHEN v->>'outcome' IN ('awaiting_post_action_evidence','awaiting_post_action_window','insufficient_post_action_coverage','signal_persists','no_current_signal_unverified','evidence_unavailable') THEN v->>'outcome' ELSE 'evidence_unavailable' END
 FROM jsonb_array_elements(s.report->'maintenance_reassessment') v
 WHERE v->>'rule'=s.rule AND (v->>'revision')::int=s.revision AND (v->>'action_generation')::bigint=s.action_generation
 AND (v->>'baseline_receipt')::uuid=s.action_receipt AND (v->>'action_at')::timestamptz=s.action_at LIMIT 1),'evidence_unavailable') END
 FROM signals s ORDER BY s.source_class,s.rule LIMIT 8
$$;


GRANT CREATE ON SCHEMA nexvanta TO nexvanta_executor;
ALTER FUNCTION nexvanta.warning_action_baselines(uuid,uuid,text) OWNER TO nexvanta_executor;
REVOKE CREATE ON SCHEMA nexvanta FROM nexvanta_executor;
REVOKE ALL ON FUNCTION nexvanta.warning_action_baselines(uuid,uuid,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.warning_action_baselines(uuid,uuid,text) TO nexvanta_diagnostics;
INSERT INTO nexvanta.schema_version(version) VALUES(16);
COMMIT;
