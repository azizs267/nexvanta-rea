-- S8.3 continuation: atomic source-specific performance sample history.
-- Stop writers/workers before applying to disposable schema 6.
BEGIN;
DO $$ BEGIN
 IF (SELECT max(version) FROM nexvanta.schema_version) IS DISTINCT FROM 6 THEN RAISE EXCEPTION 'expected schema 6'; END IF;
END $$;
CREATE TABLE nexvanta.performance_sample (
 tenant_id uuid NOT NULL, device_id uuid NOT NULL,
 source text NOT NULL CHECK(source IN ('synthetic_fixture','windows_performance_snapshot')),
 sample_at timestamptz NOT NULL CHECK(isfinite(sample_at)),
 cpu integer NOT NULL CHECK(cpu BETWEEN 0 AND 10000),
 ram integer NOT NULL CHECK(ram BETWEEN 0 AND 10000),
 disk integer NOT NULL CHECK(disk BETWEEN 0 AND 10000),
 receipt_id uuid NOT NULL,
 conflicted boolean NOT NULL DEFAULT false,
 PRIMARY KEY(tenant_id,device_id,source,sample_at),
 FOREIGN KEY(tenant_id,device_id) REFERENCES nexvanta.endpoint(tenant_id,device_id),
 FOREIGN KEY(tenant_id,receipt_id) REFERENCES nexvanta.telemetry_inbox(tenant_id,receipt_id)
);
CREATE INDEX performance_conflicts ON nexvanta.performance_sample(tenant_id,device_id,source,sample_at) WHERE conflicted;
ALTER TABLE nexvanta.performance_sample ENABLE ROW LEVEL SECURITY;
CREATE POLICY executor_performance_sample ON nexvanta.performance_sample TO nexvanta_executor USING(true) WITH CHECK(true);
GRANT SELECT,INSERT,UPDATE(conflicted) ON nexvanta.performance_sample TO nexvanta_executor;
-- Only validated processed receipts reach this fixed helper. Retain first
-- observed values, latch disagreement rather than choosing a winning value.
CREATE FUNCTION nexvanta.record_performance_samples(p_tenant uuid,p_receipt uuid)
RETURNS void LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
DECLARE obs nexvanta.telemetry_inbox%ROWTYPE; body jsonb; s jsonb; stamp timestamptz; uncertain boolean;
BEGIN
 SELECT i.* INTO STRICT obs FROM nexvanta.telemetry_inbox i JOIN nexvanta.telemetry_job j USING(tenant_id,receipt_id)
 WHERE i.tenant_id=p_tenant AND i.receipt_id=p_receipt AND i.stream='performance' AND j.status='processed' AND j.outcome='validated_performance';
 body:=convert_from(obs.payload,'UTF8')::jsonb;
 FOR s IN SELECT value FROM jsonb_array_elements(body->'samples') LOOP
  stamp:=(s->>'at')::timestamptz;
  -- PostgreSQL timestamps are microsecond resolution. Never silently use a
  -- rounded submicrosecond observation or a future-at-admission observation.
  uncertain:=(s->>'at') ~ '\.[0-9]{6}[0-9]*[1-9][0-9]*([zZ]|[+-])'
     OR stamp>obs.accepted_at OR obs.collected_at>obs.accepted_at;
  INSERT INTO nexvanta.performance_sample AS p(tenant_id,device_id,source,sample_at,cpu,ram,disk,receipt_id,conflicted)
   VALUES(obs.tenant_id,obs.device_id,body->>'source',stamp,(s->>'cpu_bp')::int,(s->>'ram_bp')::int,(s->>'os_volume_used_bp')::int,obs.receipt_id,uncertain)
   ON CONFLICT(tenant_id,device_id,source,sample_at) DO UPDATE SET conflicted=true
   WHERE NOT p.conflicted AND (EXCLUDED.conflicted OR (p.cpu,p.ram,p.disk) IS DISTINCT FROM (EXCLUDED.cpu,EXCLUDED.ram,EXCLUDED.disk));
 END LOOP;
END $$;
REVOKE ALL ON FUNCTION nexvanta.record_performance_samples(uuid,uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.record_performance_samples(uuid,uuid) TO nexvanta_executor;
CREATE FUNCTION nexvanta.performance_job_completed() RETURNS trigger
LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
BEGIN
 PERFORM nexvanta.record_performance_samples(NEW.tenant_id,NEW.receipt_id);
 RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION nexvanta.performance_job_completed() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.performance_job_completed() TO nexvanta_executor;
CREATE TRIGGER performance_job_completed AFTER UPDATE OF status ON nexvanta.telemetry_job
 FOR EACH ROW WHEN (NEW.status='processed' AND NEW.outcome='validated_performance' AND OLD.status IS DISTINCT FROM NEW.status)
 EXECUTE FUNCTION nexvanta.performance_job_completed();
-- Existing valid receipts, deterministic order. Lab only; production backfill
-- requires separate batch/checkpoint plan.
DO $$ DECLARE r record; BEGIN
 FOR r IN SELECT i.tenant_id,i.receipt_id FROM nexvanta.telemetry_inbox i JOIN nexvanta.telemetry_job j USING(tenant_id,receipt_id)
 WHERE i.stream='performance' AND j.status='processed' AND j.outcome='validated_performance' ORDER BY i.accepted_at,i.receipt_id LOOP
  PERFORM nexvanta.record_performance_samples(r.tenant_id,r.receipt_id);
 END LOOP;
END $$;
-- Bounded result: conflict marker OR at most 61 recent + 337 hourly rows.
-- One indexed probe per UTC hour, no full raw payload scans.
CREATE FUNCTION nexvanta.diagnostic_performance_history(p_tenant uuid,p_device uuid,p_source text,p_now timestamptz)
RETURNS TABLE(kind text,sample_at timestamptz,cpu integer,ram integer,disk integer,receipt_id uuid)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
BEGIN
 IF p_source IS NULL OR p_source NOT IN ('synthetic_fixture','windows_performance_snapshot') OR p_now IS NULL
 OR p_now>statement_timestamp() OR p_now<statement_timestamp()-interval '2 minutes'
 OR NOT EXISTS(SELECT 1 FROM nexvanta.endpoint e WHERE e.tenant_id=p_tenant AND e.device_id=p_device AND e.enabled) THEN RETURN; END IF;
 IF EXISTS(SELECT 1 FROM nexvanta.performance_sample s WHERE s.tenant_id=p_tenant AND s.device_id=p_device AND s.source=p_source AND s.sample_at BETWEEN p_now-interval '336 hours' AND p_now AND s.conflicted) THEN
  RETURN QUERY SELECT 'conflict'::text,NULL::timestamptz,NULL::int,NULL::int,NULL::int,NULL::uuid; RETURN;
 END IF;
 RETURN QUERY SELECT 'recent'::text,s.sample_at,s.cpu,s.ram,s.disk,s.receipt_id FROM nexvanta.performance_sample s
 WHERE s.tenant_id=p_tenant AND s.device_id=p_device AND s.source=p_source AND s.sample_at BETWEEN p_now-interval '30 minutes' AND p_now
 ORDER BY s.sample_at DESC LIMIT 61;
 RETURN QUERY SELECT 'hourly'::text,s.sample_at,s.cpu,s.ram,s.disk,s.receipt_id
 FROM generate_series(date_trunc('hour',p_now-interval '336 hours','UTC'),date_trunc('hour',p_now,'UTC'),interval '1 hour') h(bucket)
 CROSS JOIN LATERAL (SELECT v.sample_at,v.cpu,v.ram,v.disk,v.receipt_id FROM nexvanta.performance_sample v
 WHERE v.tenant_id=p_tenant AND v.device_id=p_device AND v.source=p_source
 AND v.sample_at>=greatest(h.bucket,p_now-interval '336 hours') AND v.sample_at<h.bucket+interval '1 hour' AND v.sample_at<=p_now
 ORDER BY v.sample_at DESC LIMIT 1) s ORDER BY s.sample_at;
END $$;
GRANT CREATE ON SCHEMA nexvanta TO nexvanta_executor;
ALTER FUNCTION nexvanta.diagnostic_performance_history(uuid,uuid,text,timestamptz) OWNER TO nexvanta_executor;
REVOKE CREATE ON SCHEMA nexvanta FROM nexvanta_executor;
REVOKE ALL ON FUNCTION nexvanta.diagnostic_performance_history(uuid,uuid,text,timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.diagnostic_performance_history(uuid,uuid,text,timestamptz) TO nexvanta_diagnostics;
INSERT INTO nexvanta.schema_version(version) VALUES(7);
COMMIT;
