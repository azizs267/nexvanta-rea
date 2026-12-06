-- S8.4.2a: immutable reviewed bundle revisions, tenant and source scoped.
BEGIN;
DO $$ BEGIN
 IF (SELECT max(version) FROM nexvanta.schema_version) IS DISTINCT FROM 11 THEN RAISE EXCEPTION 'expected schema 11'; END IF;
END $$;
CREATE ROLE nexvanta_advisory_publisher NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
GRANT USAGE ON SCHEMA nexvanta TO nexvanta_advisory_publisher;
GRANT SELECT ON nexvanta.schema_version TO nexvanta_advisory_publisher;
CREATE TABLE nexvanta.advisory_bundle_revision (
 tenant_id uuid NOT NULL REFERENCES nexvanta.tenant(tenant_id),
 source text NOT NULL CHECK(source IN ('operator_curated','synthetic_fixture')),
 revision int NOT NULL CHECK(revision BETWEEN 1 AND 32),
 published_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 publisher name NOT NULL,
 bundle bytea NOT NULL CHECK(octet_length(bundle) BETWEEN 1 AND 131072),
 bundle_sha256 bytea GENERATED ALWAYS AS (sha256(bundle)) STORED,
 PRIMARY KEY(tenant_id,source,revision)
);
ALTER TABLE nexvanta.advisory_bundle_revision ENABLE ROW LEVEL SECURITY;
CREATE POLICY executor_advisory_bundle ON nexvanta.advisory_bundle_revision TO nexvanta_executor USING(true) WITH CHECK(true);
GRANT SELECT,INSERT ON nexvanta.advisory_bundle_revision TO nexvanta_executor;

-- Internal trusted roles only. No tenant-facing raw document or mutation grant.
CREATE FUNCTION nexvanta.read_advisory_bundle(p_tenant uuid,p_source text)
RETURNS TABLE(revision int,published_at timestamptz,bundle_sha256 text,bundle bytea)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
 SELECT b.revision,b.published_at,encode(b.bundle_sha256,'hex'),b.bundle
 FROM nexvanta.advisory_bundle_revision b WHERE b.tenant_id=p_tenant AND b.source=p_source
 ORDER BY b.revision DESC LIMIT 1
$$;
-- Publisher is trusted to run semantic review in the application. SQL enforces
-- source envelope, revision CAS, size and exact immutable bytes, not authenticity.
CREATE FUNCTION nexvanta.publish_advisory_bundle(p_tenant uuid,p_source text,p_expected int,p_prior_sha text,p_bundle bytea)
RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY DEFINER SET search_path=pg_catalog,nexvanta,pg_temp AS $$
DECLARE prior int;prior_sha text;body jsonb;n int;
BEGIN
 IF p_tenant IS NULL OR p_source IS NULL OR p_source NOT IN ('operator_curated','synthetic_fixture')
 OR p_expected IS NULL OR p_expected<0 OR p_expected>=32 OR p_bundle IS NULL OR octet_length(p_bundle) NOT BETWEEN 1 AND 131072 THEN RETURN false; END IF;
 body:=convert_from(p_bundle,'UTF8')::jsonb;
 IF jsonb_typeof(body) IS DISTINCT FROM 'object' OR body#>>'{catalog,source}' IS DISTINCT FROM p_source OR body#>>'{mapping,source}' IS DISTINCT FROM p_source
 OR (body->'risk'<>'null'::jsonb AND body#>>'{risk,source}' IS DISTINCT FROM p_source) THEN RETURN false; END IF;
 SELECT b.revision,encode(b.bundle_sha256,'hex') INTO prior,prior_sha FROM nexvanta.advisory_bundle_revision b
 WHERE b.tenant_id=p_tenant AND b.source=p_source ORDER BY b.revision DESC LIMIT 1;
 IF coalesce(prior,0)<>p_expected OR coalesce(prior_sha,'') IS DISTINCT FROM p_prior_sha THEN RETURN false; END IF;
 INSERT INTO nexvanta.advisory_bundle_revision(tenant_id,source,revision,publisher,bundle)
 VALUES(p_tenant,p_source,p_expected+1,session_user,p_bundle) ON CONFLICT DO NOTHING;
 GET DIAGNOSTICS n=ROW_COUNT;RETURN n=1;
END $$;
GRANT CREATE ON SCHEMA nexvanta TO nexvanta_executor;
ALTER FUNCTION nexvanta.read_advisory_bundle(uuid,text) OWNER TO nexvanta_executor;
ALTER FUNCTION nexvanta.publish_advisory_bundle(uuid,text,int,text,bytea) OWNER TO nexvanta_executor;
REVOKE CREATE ON SCHEMA nexvanta FROM nexvanta_executor;
REVOKE ALL ON FUNCTION nexvanta.read_advisory_bundle(uuid,text),nexvanta.publish_advisory_bundle(uuid,text,int,text,bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION nexvanta.read_advisory_bundle(uuid,text) TO nexvanta_diagnostics,nexvanta_advisory_publisher;
GRANT EXECUTE ON FUNCTION nexvanta.publish_advisory_bundle(uuid,text,int,text,bytea) TO nexvanta_advisory_publisher;
INSERT INTO nexvanta.schema_version(version) VALUES(12);
COMMIT;
