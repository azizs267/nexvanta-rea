-- S8.4.4: immutable first observed outcome per action/category.
BEGIN;
DO $$ BEGIN
 IF (SELECT max(version) FROM nexvanta.schema_version) IS DISTINCT FROM 17 THEN RAISE EXCEPTION 'expected schema 17'; END IF;
END $$;
CREATE TABLE nexvanta.warning_action_observation (
 tenant_id uuid NOT NULL,device_id uuid NOT NULL,source_class text NOT NULL,rule text NOT NULL,
 action_revision int NOT NULL,outcome text NOT NULL CHECK(outcome IN ('signal_persists','no_current_signal_unverified')),
 observed_at timestamptz NOT NULL,evaluation_generation bigint NOT NULL,
 evidence_receipt uuid NOT NULL,
 PRIMARY KEY(tenant_id,device_id,source_class,rule,action_revision,outcome),
 FOREIGN KEY(tenant_id,device_id,source_class,rule,action_revision) REFERENCES nexvanta.warning_workflow_audit(tenant_id,device_id,source_class,rule,revision),
 FOREIGN KEY(tenant_id,evidence_receipt) REFERENCES nexvanta.telemetry_inbox(tenant_id,receipt_id)
);
CREATE TABLE nexvanta.security_action_observation (
 tenant_id uuid NOT NULL,device_id uuid NOT NULL,source_class text NOT NULL,cve text NOT NULL,
 action_revision int NOT NULL,outcome text NOT NULL CHECK(outcome IN ('potential_match_persists','no_current_match_unverified')),
 observed_at timestamptz NOT NULL,evaluation_generation bigint NOT NULL,catalog_revision int NOT NULL,
 evidence_receipt uuid NOT NULL,
 PRIMARY KEY(tenant_id,device_id,source_class,cve,action_revision,outcome),
 FOREIGN KEY(tenant_id,device_id,source_class,cve,action_revision) REFERENCES nexvanta.security_maintenance_audit(tenant_id,device_id,source_class,cve,revision),
 FOREIGN KEY(tenant_id,evidence_receipt) REFERENCES nexvanta.telemetry_inbox(tenant_id,receipt_id)
);
ALTER TABLE nexvanta.warning_action_observation ENABLE ROW LEVEL SECURITY;
ALTER TABLE nexvanta.security_action_observation ENABLE ROW LEVEL SECURITY;
CREATE POLICY executor_warning_observation ON nexvanta.warning_action_observation TO nexvanta_executor USING(true) WITH CHECK(true);
CREATE POLICY executor_security_observation ON nexvanta.security_action_observation TO nexvanta_executor USING(true) WITH CHECK(true);
GRANT SELECT,INSERT ON nexvanta.warning_action_observation,nexvanta.security_action_observation TO nexvanta_executor;

-- Called only by persisted reports, inside the already generation-fenced
-- finish transaction. Do not record pending, unavailable or legacy baselines.
CREATE FUNCTION nexvanta.capture_warning_observation() RETURNS trigger
LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
BEGIN
 INSERT INTO nexvanta.warning_action_observation(tenant_id,device_id,source_class,rule,action_revision,outcome,observed_at,evaluation_generation,evidence_receipt)
 SELECT i.tenant_id,i.device_id,i.source_class,i.rule,i.revision,v->>'outcome',NEW.evaluated_at,NEW.generation,b.receipt_id
 FROM nexvanta.warning_incident i
 JOIN nexvanta.warning_workflow_audit a ON (a.tenant_id,a.device_id,a.source_class,a.rule,a.revision)=(i.tenant_id,i.device_id,i.source_class,i.rule,i.revision)
 JOIN nexvanta.endpoint e ON (e.tenant_id,e.device_id)=(i.tenant_id,i.device_id)
 CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(NEW.report->'maintenance_reassessment')='array' THEN NEW.report->'maintenance_reassessment' ELSE '[]'::jsonb END) v
 JOIN nexvanta.telemetry_inbox b ON b.tenant_id=i.tenant_id AND b.device_id=i.device_id AND b.receipt_id=(v->>'current_receipt')::uuid
 JOIN nexvanta.telemetry_projection p ON (p.tenant_id,p.device_id,p.stream,p.receipt_id)=(b.tenant_id,b.device_id,b.stream,b.receipt_id)
 JOIN nexvanta.telemetry_job j ON j.tenant_id=b.tenant_id AND j.receipt_id=b.receipt_id AND p.collected_at=b.collected_at AND p.accepted_at=b.accepted_at
 WHERE (i.tenant_id,i.device_id,i.source_class)=(NEW.tenant_id,NEW.device_id,NEW.source_class)
 AND e.enabled AND i.stage='awaiting_reassessment' AND a.action='record_action'
 AND a.baseline_receipt=i.action_receipt AND a.baseline_generation=i.action_generation AND a.changed_at=i.action_at
 AND v->>'rule'=i.rule AND (v->>'revision')::int=i.revision AND (v->>'action_generation')::bigint=i.action_generation
 AND (v->>'baseline_receipt')::uuid=i.action_receipt AND (v->>'action_at')::timestamptz=i.action_at
 AND v->>'outcome' IN ('signal_persists','no_current_signal_unverified')
 AND NEW.generation>i.action_generation AND NEW.evaluated_at>i.action_at
 AND b.receipt_id<>i.action_receipt AND b.collected_at>i.action_at AND b.accepted_at>i.action_at AND b.accepted_at<=NEW.evaluated_at
 AND j.status='processed' AND j.outcome='validated_'||b.stream
 AND b.stream=CASE i.rule WHEN 'EW-RESTART' THEN 'system' WHEN 'EW-APP' THEN 'application' ELSE 'performance' END
 AND p.source=CASE WHEN i.source_class='synthetic' THEN 'synthetic_fixture' WHEN b.stream='system' THEN 'windows_system_snapshot' WHEN b.stream='application' THEN 'windows_application_snapshot' ELSE 'windows_performance_snapshot' END
 AND (NEW.report->'evidence') @> jsonb_build_array(jsonb_build_object('stream',b.stream,'receipt_id',b.receipt_id::text,'source',p.source))
 AND b.collected_at>i.action_at+CASE WHEN b.stream='performance' THEN interval '10 minutes' ELSE interval '48 hours' END
 AND ((v->>'outcome'='signal_persists')=((NEW.report#>'{early_warnings,current_signals}') @> jsonb_build_array(jsonb_build_object('rule',i.rule,'source_class',i.source_class))))
 ON CONFLICT DO NOTHING;
 RETURN NEW;
END $$;
CREATE FUNCTION nexvanta.capture_security_observation() RETURNS trigger
LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
BEGIN
 INSERT INTO nexvanta.security_action_observation(tenant_id,device_id,source_class,cve,action_revision,outcome,observed_at,evaluation_generation,catalog_revision,evidence_receipt)
 SELECT i.tenant_id,i.device_id,i.source_class,i.cve,i.revision,
 CASE WHEN (NEW.report->'priorities') @> jsonb_build_array(jsonb_build_object('cve_id',i.cve)) THEN 'potential_match_persists' ELSE 'no_current_match_unverified' END,
 NEW.evaluated_at,NEW.generation,NEW.catalog_revision,b.receipt_id
 FROM nexvanta.security_incident i
 JOIN nexvanta.security_maintenance_audit a ON (a.tenant_id,a.device_id,a.source_class,a.cve,a.revision)=(i.tenant_id,i.device_id,i.source_class,i.cve,i.revision)
 JOIN nexvanta.endpoint e ON (e.tenant_id,e.device_id)=(i.tenant_id,i.device_id)
 JOIN nexvanta.telemetry_inbox b ON b.tenant_id=i.tenant_id AND b.device_id=i.device_id AND b.receipt_id=NEW.inventory_receipt AND b.stream='software'
 JOIN nexvanta.telemetry_projection p ON (p.tenant_id,p.device_id,p.stream,p.receipt_id)=(b.tenant_id,b.device_id,b.stream,b.receipt_id)
 JOIN nexvanta.telemetry_job j ON j.tenant_id=b.tenant_id AND j.receipt_id=b.receipt_id AND p.collected_at=b.collected_at AND p.accepted_at=b.accepted_at
 WHERE (i.tenant_id,i.device_id,i.source_class)=(NEW.tenant_id,NEW.device_id,NEW.source_class)
 AND e.enabled AND i.stage='awaiting_reassessment' AND a.action='record_action'
 AND a.baseline_receipt=i.action_receipt AND a.baseline_generation=i.action_generation AND a.baseline_catalog_revision=i.action_catalog_revision AND a.changed_at=i.action_at
 AND NEW.generation>i.action_generation AND NEW.catalog_revision=i.action_catalog_revision AND NEW.evaluated_at>i.action_at
 AND b.receipt_id<>i.action_receipt AND b.collected_at>i.action_at AND b.accepted_at>i.action_at AND b.accepted_at<=NEW.evaluated_at
 AND j.status='processed' AND j.outcome='validated_software'
 AND p.source=CASE i.source_class WHEN 'synthetic' THEN 'synthetic_fixture' ELSE 'windows_machine_software_snapshot' END
 AND NEW.report->>'status' IN ('potential_matches_observed','no_exact_mapping_match')
 ON CONFLICT DO NOTHING;
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION nexvanta.capture_warning_observation(),nexvanta.capture_security_observation() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.capture_warning_observation(),nexvanta.capture_security_observation() TO nexvanta_executor;
CREATE TRIGGER capture_warning_observation AFTER INSERT OR UPDATE OF report ON nexvanta.diagnostic_report FOR EACH ROW EXECUTE FUNCTION nexvanta.capture_warning_observation();
CREATE TRIGGER capture_security_observation AFTER INSERT OR UPDATE OF report ON nexvanta.security_report FOR EACH ROW EXECUTE FUNCTION nexvanta.capture_security_observation();

-- Historical action records, not current status or verified fix advice.
-- A fixed incident has at most 32 revisions and two first observations
-- per action. Legacy action with no baseline is explicitly labelled.
CREATE FUNCTION nexvanta.review_incident_knowledge(p_device uuid,p_kind text,p_class text,p_issue text)
RETURNS TABLE(action_revision int,action_at timestamptz,baseline_generation bigint,baseline_catalog_revision int,baseline_receipt uuid,outcome text,observed_at timestamptz,evaluation_generation bigint,evidence_receipt uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
 SELECT * FROM (
 SELECT a.revision,a.changed_at,a.baseline_generation,NULL::int,a.baseline_receipt,
 coalesce(o.outcome,CASE WHEN a.baseline_receipt IS NULL THEN 'legacy_baseline_unavailable' ELSE 'no_recorded_eligible_observation' END),
 o.observed_at,o.evaluation_generation,o.evidence_receipt
 FROM nexvanta.warning_workflow_audit a LEFT JOIN nexvanta.warning_action_observation o
 ON (o.tenant_id,o.device_id,o.source_class,o.rule,o.action_revision)=(a.tenant_id,a.device_id,a.source_class,a.rule,a.revision)
 WHERE p_kind='reliability' AND a.tenant_id=nexvanta.session_tenant() AND nexvanta.session_access() IN ('manager','technician')
 AND a.device_id=p_device AND a.source_class=p_class AND a.rule=p_issue AND a.action='record_action'
 UNION ALL
 SELECT a.revision,a.changed_at,a.baseline_generation,a.baseline_catalog_revision,a.baseline_receipt,
 coalesce(o.outcome,'no_recorded_eligible_observation'),o.observed_at,o.evaluation_generation,o.evidence_receipt
 FROM nexvanta.security_maintenance_audit a LEFT JOIN nexvanta.security_action_observation o
 ON (o.tenant_id,o.device_id,o.source_class,o.cve,o.action_revision)=(a.tenant_id,a.device_id,a.source_class,a.cve,a.revision)
 WHERE p_kind='security' AND a.tenant_id=nexvanta.session_tenant() AND nexvanta.session_access() IN ('manager','technician')
 AND a.device_id=p_device AND a.source_class=p_class AND a.cve=p_issue AND a.action='record_action'
 ) history ORDER BY 1,7 NULLS LAST,6 LIMIT 64
$$;
GRANT CREATE ON SCHEMA nexvanta TO nexvanta_executor;
ALTER FUNCTION nexvanta.review_incident_knowledge(uuid,text,text,text) OWNER TO nexvanta_executor;
REVOKE CREATE ON SCHEMA nexvanta FROM nexvanta_executor;
REVOKE ALL ON FUNCTION nexvanta.review_incident_knowledge(uuid,text,text,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.review_incident_knowledge(uuid,text,text,text) TO nexvanta_manager,nexvanta_technician;
INSERT INTO nexvanta.schema_version(version) VALUES(18);
COMMIT;
