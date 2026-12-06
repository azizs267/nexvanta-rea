-- S8.4.3a: tenant-bound security maintenance review and audited actions.
BEGIN;
DO $$ BEGIN
 IF (SELECT max(version) FROM nexvanta.schema_version) IS DISTINCT FROM 14 THEN RAISE EXCEPTION 'expected schema 14'; END IF;
END $$;
ALTER TABLE nexvanta.security_incident
 ADD COLUMN revision int NOT NULL DEFAULT 0 CHECK(revision BETWEEN 0 AND 32),
 ADD COLUMN stage text NOT NULL DEFAULT 'proposed' CHECK(stage IN ('proposed','acknowledged','assigned','investigating','awaiting_reassessment')),
 ADD COLUMN assignee name, ADD COLUMN assignee_oid oid,
 ADD COLUMN action_at timestamptz, ADD COLUMN action_generation bigint, ADD COLUMN action_catalog_revision int,
 ADD COLUMN action_receipt uuid,
 ADD FOREIGN KEY(tenant_id,action_receipt) REFERENCES nexvanta.telemetry_inbox(tenant_id,receipt_id),
 ADD CHECK ((stage IN ('proposed','acknowledged') AND assignee IS NULL AND assignee_oid IS NULL) OR
 (stage IN ('assigned','investigating','awaiting_reassessment') AND assignee IS NOT NULL AND assignee_oid IS NOT NULL)),
 ADD CHECK ((stage='awaiting_reassessment' AND action_at IS NOT NULL AND action_generation IS NOT NULL AND action_catalog_revision IS NOT NULL AND action_receipt IS NOT NULL) OR
 (stage<>'awaiting_reassessment' AND action_at IS NULL AND action_generation IS NULL AND action_catalog_revision IS NULL AND action_receipt IS NULL));
CREATE TABLE nexvanta.security_maintenance_audit (
 tenant_id uuid NOT NULL,device_id uuid NOT NULL,source_class text NOT NULL,cve text NOT NULL,
 revision int NOT NULL CHECK(revision BETWEEN 1 AND 32),actor name NOT NULL,
 actor_role text NOT NULL CHECK(actor_role IN ('manager','technician')),
 action text NOT NULL CHECK(action IN ('acknowledge','assign','start','record_action','resume')),
 old_stage text NOT NULL,new_stage text NOT NULL,assignee name,changed_at timestamptz NOT NULL,
 baseline_generation bigint,baseline_catalog_revision int,baseline_receipt uuid,
 FOREIGN KEY(tenant_id,baseline_receipt) REFERENCES nexvanta.telemetry_inbox(tenant_id,receipt_id),
 CHECK((action='record_action' AND baseline_generation IS NOT NULL AND baseline_catalog_revision IS NOT NULL AND baseline_receipt IS NOT NULL) OR (action<>'record_action' AND baseline_generation IS NULL AND baseline_catalog_revision IS NULL AND baseline_receipt IS NULL)),
 PRIMARY KEY(tenant_id,device_id,source_class,cve,revision),
 FOREIGN KEY(tenant_id,device_id,source_class,cve) REFERENCES nexvanta.security_incident(tenant_id,device_id,source_class,cve)
);
ALTER TABLE nexvanta.security_maintenance_audit ENABLE ROW LEVEL SECURITY;
CREATE POLICY executor_security_audit ON nexvanta.security_maintenance_audit TO nexvanta_executor USING(true) WITH CHECK(true);
GRANT SELECT,INSERT ON nexvanta.security_maintenance_audit TO nexvanta_executor;
GRANT SELECT ON nexvanta.security_maintenance_audit TO nexvanta_manager;
CREATE POLICY tenant_security_audit ON nexvanta.security_maintenance_audit FOR SELECT TO nexvanta_manager
 USING(tenant_id=nexvanta.session_tenant() AND nexvanta.session_access()='manager');

CREATE INDEX security_report_refresh ON nexvanta.security_report(evaluated_at,tenant_id,device_id,source_class);
CREATE FUNCTION nexvanta.refresh_security_reviews() RETURNS integer
LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
DECLARE n int;
BEGIN
 WITH due AS (
 SELECT w.tenant_id,w.device_id,w.source_class FROM nexvanta.security_report r
 JOIN nexvanta.security_work w USING(tenant_id,device_id,source_class)
 JOIN nexvanta.endpoint e USING(tenant_id,device_id)
 JOIN nexvanta.security_catalog_head h ON h.tenant_id=w.tenant_id AND h.source=CASE w.source_class WHEN 'synthetic' THEN 'synthetic_fixture' ELSE 'operator_curated' END
 WHERE e.enabled AND w.generation=w.completed_generation AND w.completed_revision=h.revision AND w.lease_token IS NULL
 AND r.generation=w.generation AND r.catalog_revision=h.revision AND r.evaluated_at<=statement_timestamp()-interval '60 seconds'
 ORDER BY r.evaluated_at,w.tenant_id,w.device_id,w.source_class LIMIT 16 FOR UPDATE OF w SKIP LOCKED
 )
 UPDATE nexvanta.security_work w SET generation=w.generation+1,changed_at=clock_timestamp(),attempts=0 FROM due
 WHERE (w.tenant_id,w.device_id,w.source_class)=(due.tenant_id,due.device_id,due.source_class);
 GET DIAGNOSTICS n=ROW_COUNT;RETURN n;
END $$;
CREATE FUNCTION nexvanta.security_review_state(p_enabled boolean,p_generation bigint,p_completed bigint,p_head int,p_completed_revision int,p_attempt_revision int,p_attempts int,p_lease_until timestamptz,p_report_generation bigint,p_report_revision int,p_evaluated timestamptz,p_now timestamptz)
RETURNS text LANGUAGE sql IMMUTABLE SECURITY INVOKER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
 SELECT CASE WHEN NOT p_enabled THEN 'device_disabled'
 WHEN p_head IS NULL THEN 'catalog_unavailable'
 WHEN (p_generation>p_completed OR p_head<>p_completed_revision) AND p_lease_until>p_now THEN 'evaluating'
 WHEN (p_generation>p_completed OR p_head<>p_completed_revision) AND p_attempt_revision=p_head AND p_attempts>=3 THEN 'evaluation_exhausted'
 WHEN p_generation>p_completed OR p_head<>p_completed_revision THEN 'evaluation_pending'
 WHEN p_report_generation IS DISTINCT FROM p_generation OR p_report_revision IS DISTINCT FROM p_head OR p_evaluated IS NULL THEN 'report_unavailable'
 WHEN p_evaluated>p_now OR p_evaluated<=p_now-interval '60 seconds' THEN 'report_stale'
 ELSE 'evaluated_recently' END
$$;
CREATE FUNCTION nexvanta.review_security_queue(p_after_device uuid,p_after_class text)
RETURNS TABLE(device_id uuid,source_class text,generation bigint,catalog_revision int,evaluated_at timestamptz,review_state text,assessment_status text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
 WITH scoped AS (
 SELECT w.device_id,w.source_class,w.generation,h.revision,r.evaluated_at,r.report,
 nexvanta.security_review_state(e.enabled,w.generation,w.completed_generation,h.revision,w.completed_revision,w.attempt_revision,w.attempts,w.lease_until,r.generation,r.catalog_revision,r.evaluated_at,statement_timestamp()) AS state
 FROM nexvanta.security_work w JOIN nexvanta.endpoint e USING(tenant_id,device_id)
 LEFT JOIN nexvanta.security_catalog_head h ON h.tenant_id=w.tenant_id AND h.source=CASE w.source_class WHEN 'synthetic' THEN 'synthetic_fixture' ELSE 'operator_curated' END
 LEFT JOIN nexvanta.security_report r ON r.tenant_id=w.tenant_id AND r.device_id=w.device_id AND r.source_class=w.source_class
 WHERE w.tenant_id=nexvanta.session_tenant() AND nexvanta.session_access() IN ('manager','technician')
 AND ((p_after_device IS NULL AND p_after_class IS NULL) OR
 (p_after_device IS NOT NULL AND p_after_class IN ('native','synthetic') AND (w.device_id,w.source_class)>(p_after_device,p_after_class)))
 ORDER BY w.device_id,w.source_class LIMIT 50
 )
 SELECT s.device_id,s.source_class,s.generation,s.revision,s.evaluated_at,s.state,CASE WHEN s.state='evaluated_recently' THEN s.report->>'status' ELSE 'unavailable' END FROM scoped s ORDER BY s.device_id,s.source_class
$$;
CREATE FUNCTION nexvanta.review_security_incidents(p_device uuid,p_after_class text,p_after_cve text)
RETURNS TABLE(source_class text,cve text,stage text,revision int,assignee name,assignment_active boolean,last_qualifying_priority text,opened_at timestamptz,review_state text,current_match text,reassessment text,recommended_review text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
 WITH scoped AS (
 SELECT i.*,r.report,r.generation AS report_generation,r.catalog_revision AS report_revision,r.evaluated_at,r.inventory_receipt,
 b.collected_at,b.accepted_at,
 nexvanta.security_review_state(e.enabled,w.generation,w.completed_generation,h.revision,w.completed_revision,w.attempt_revision,w.attempts,w.lease_until,r.generation,r.catalog_revision,r.evaluated_at,statement_timestamp()) AS state
 FROM nexvanta.security_incident i JOIN nexvanta.endpoint e USING(tenant_id,device_id)
 JOIN nexvanta.security_work w USING(tenant_id,device_id,source_class)
 LEFT JOIN nexvanta.security_catalog_head h ON h.tenant_id=i.tenant_id AND h.source=CASE i.source_class WHEN 'synthetic' THEN 'synthetic_fixture' ELSE 'operator_curated' END
 LEFT JOIN nexvanta.security_report r ON r.tenant_id=w.tenant_id AND r.device_id=w.device_id AND r.source_class=w.source_class
 LEFT JOIN nexvanta.telemetry_inbox b ON b.tenant_id=i.tenant_id AND b.receipt_id=r.inventory_receipt AND b.device_id=i.device_id AND b.stream='software'
 WHERE i.tenant_id=nexvanta.session_tenant() AND i.device_id=p_device AND nexvanta.session_access() IN ('manager','technician')
 AND ((p_after_class IS NULL AND p_after_cve IS NULL) OR (p_after_class IN ('native','synthetic') AND p_after_cve IS NOT NULL AND length(p_after_cve)<=32 AND (i.source_class,i.cve)>(p_after_class,p_after_cve)))
 ORDER BY i.source_class,i.cve LIMIT 50
 ), matches AS (
 SELECT s.*,CASE WHEN s.state<>'evaluated_recently' THEN 'unavailable'
 WHEN (s.report->'priorities') @> jsonb_build_array(jsonb_build_object('cve_id',s.cve)) THEN 'potential_match_at_evaluation'
 WHEN s.report->>'status' IN ('potential_matches_observed','no_exact_mapping_match') THEN 'no_current_match_unverified'
 ELSE 'evidence_unavailable' END AS match_state FROM scoped s
 )
 SELECT s.source_class,s.cve,s.stage,s.revision,s.assignee,
 EXISTS(SELECT 1 FROM nexvanta.tenant_principal p JOIN pg_catalog.pg_roles g ON g.oid=p.role_oid AND g.rolname=p.role_name
 WHERE p.tenant_id=s.tenant_id AND p.role_oid=s.assignee_oid AND p.role_name=s.assignee AND p.enabled AND p.access_role='technician' AND pg_has_role(g.oid,'nexvanta_technician','MEMBER')),
 s.review_queue,s.opened_at,s.state,s.match_state,
 CASE WHEN s.stage<>'awaiting_reassessment' THEN 'not_requested'
 WHEN s.state<>'evaluated_recently' THEN 'evaluation_unavailable'
 WHEN s.report_generation<=s.action_generation OR s.evaluated_at<=s.action_at THEN 'awaiting_new_evaluation'
 WHEN s.report_revision IS DISTINCT FROM s.action_catalog_revision THEN 'catalog_changed_review_required'
 WHEN s.inventory_receipt IS NULL OR s.inventory_receipt=s.action_receipt OR s.collected_at IS NULL OR s.accepted_at IS NULL OR s.collected_at<=s.action_at OR s.accepted_at<=s.action_at THEN 'awaiting_post_action_inventory'
 WHEN s.match_state='potential_match_at_evaluation' THEN 'potential_match_persists'
 WHEN s.match_state='no_current_match_unverified' THEN 'no_current_match_unverified'
 ELSE 'evidence_unavailable' END,
 CASE WHEN s.match_state='potential_match_at_evaluation' THEN 'verify_vendor_applicability_and_review_approved_maintenance'
 WHEN s.match_state='no_current_match_unverified' THEN 'verify_inventory_and_maintenance_outcome'
 ELSE 'refresh_evidence_before_maintenance_decision' END
 FROM matches s ORDER BY s.source_class,s.cve
$$;
CREATE FUNCTION nexvanta.transition_security_incident(p_device uuid,p_class text,p_cve text,p_revision int,p_action text,p_assignee name)
RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
DECLARE principal nexvanta.tenant_principal%ROWTYPE;target nexvanta.tenant_principal%ROWTYPE;
 i nexvanta.security_incident%ROWTYPE;w nexvanta.security_work%ROWTYPE;r nexvanta.security_report%ROWTYPE;
 enabled_now boolean;head int;next_stage text;next_name name;next_oid oid;next_action_at timestamptz;next_action_gen bigint;next_catalog int;next_receipt uuid;stamp timestamptz;
BEGIN
 SELECT p.* INTO principal FROM nexvanta.tenant_principal p WHERE p.role_oid=(SELECT oid FROM pg_catalog.pg_roles WHERE rolname=session_user)
 AND p.role_name=session_user AND p.enabled AND p.access_role=nexvanta.session_access() AND p.access_role IN ('manager','technician') FOR SHARE;
 IF NOT FOUND THEN RAISE EXCEPTION 'security incident operator required' USING ERRCODE='42501'; END IF;
 IF p_revision IS NULL OR p_revision<0 OR p_revision>=32 OR p_action IS NULL OR (p_action<>'assign' AND p_assignee IS NOT NULL) THEN RETURN false; END IF;
 SELECT h.revision INTO head FROM nexvanta.security_catalog_head h WHERE h.tenant_id=principal.tenant_id AND h.source=CASE p_class WHEN 'synthetic' THEN 'synthetic_fixture' WHEN 'native' THEN 'operator_curated' END FOR SHARE;
 IF NOT FOUND THEN RETURN false; END IF;
 SELECT e.enabled INTO enabled_now FROM nexvanta.endpoint e WHERE e.tenant_id=principal.tenant_id AND e.device_id=p_device FOR SHARE;
 IF NOT FOUND OR NOT enabled_now THEN RETURN false; END IF;
 SELECT x.* INTO w FROM nexvanta.security_work x WHERE (x.tenant_id,x.device_id,x.source_class)=(principal.tenant_id,p_device,p_class) FOR UPDATE;
 IF NOT FOUND THEN RETURN false; END IF;
 SELECT x.* INTO i FROM nexvanta.security_incident x WHERE (x.tenant_id,x.device_id,x.source_class,x.cve)=(principal.tenant_id,p_device,p_class,p_cve) FOR UPDATE;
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
   SELECT x.* INTO r FROM nexvanta.security_report x WHERE (x.tenant_id,x.device_id,x.source_class)=(i.tenant_id,i.device_id,i.source_class);
   IF NOT FOUND OR nexvanta.security_review_state(enabled_now,w.generation,w.completed_generation,head,w.completed_revision,w.attempt_revision,w.attempts,w.lease_until,r.generation,r.catalog_revision,r.evaluated_at,stamp)<>'evaluated_recently'
   OR r.inventory_receipt IS NULL OR NOT coalesce((r.report->'priorities') @> jsonb_build_array(jsonb_build_object('cve_id',i.cve)),false) THEN RETURN false; END IF;
   next_stage:='awaiting_reassessment';next_action_at:=stamp;next_action_gen:=w.generation;next_catalog:=head;next_receipt:=r.inventory_receipt;
   UPDATE nexvanta.security_work x SET generation=x.generation+1,changed_at=stamp,attempts=0 WHERE (x.tenant_id,x.device_id,x.source_class)=(i.tenant_id,i.device_id,i.source_class);
  ELSIF p_action='resume' AND i.stage='awaiting_reassessment' THEN next_stage:='investigating';
  ELSE RETURN false; END IF;
 ELSE RETURN false; END IF;
 UPDATE nexvanta.security_incident x SET revision=i.revision+1,stage=next_stage,assignee=next_name,assignee_oid=next_oid,action_at=next_action_at,
 action_generation=next_action_gen,action_catalog_revision=next_catalog,action_receipt=next_receipt
 WHERE (x.tenant_id,x.device_id,x.source_class,x.cve)=(i.tenant_id,i.device_id,i.source_class,i.cve);
 INSERT INTO nexvanta.security_maintenance_audit(tenant_id,device_id,source_class,cve,revision,actor,actor_role,action,old_stage,new_stage,assignee,changed_at,baseline_generation,baseline_catalog_revision,baseline_receipt)
 VALUES(i.tenant_id,i.device_id,i.source_class,i.cve,i.revision+1,principal.role_name,principal.access_role,p_action,i.stage,next_stage,next_name,stamp,next_action_gen,next_catalog,next_receipt);
 RETURN true;
END $$;
GRANT CREATE ON SCHEMA nexvanta TO nexvanta_executor;
ALTER FUNCTION nexvanta.refresh_security_reviews() OWNER TO nexvanta_executor;
ALTER FUNCTION nexvanta.security_review_state(boolean,bigint,bigint,int,int,int,int,timestamptz,bigint,int,timestamptz,timestamptz) OWNER TO nexvanta_executor;
ALTER FUNCTION nexvanta.review_security_queue(uuid,text) OWNER TO nexvanta_executor;
ALTER FUNCTION nexvanta.review_security_incidents(uuid,text,text) OWNER TO nexvanta_executor;
ALTER FUNCTION nexvanta.transition_security_incident(uuid,text,text,int,text,name) OWNER TO nexvanta_executor;
REVOKE CREATE ON SCHEMA nexvanta FROM nexvanta_executor;
REVOKE ALL ON FUNCTION nexvanta.refresh_security_reviews(),nexvanta.security_review_state(boolean,bigint,bigint,int,int,int,int,timestamptz,bigint,int,timestamptz,timestamptz),nexvanta.review_security_queue(uuid,text),nexvanta.review_security_incidents(uuid,text,text),nexvanta.transition_security_incident(uuid,text,text,int,text,name) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.refresh_security_reviews() TO nexvanta_evaluator;
GRANT EXECUTE ON FUNCTION nexvanta.review_security_queue(uuid,text),nexvanta.review_security_incidents(uuid,text,text),nexvanta.transition_security_incident(uuid,text,text,int,text,name) TO nexvanta_manager,nexvanta_technician;
INSERT INTO nexvanta.schema_version(version) VALUES(15);
COMMIT;
