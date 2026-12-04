-- PostgreSQL 16+ candidate migration; fresh isolated database only.
-- DBA creates eop_owner, eop_app (NOLOGIN group, NOSUPERUSER NOBYPASSRLS),
-- and dedicated login/member before running as eop_owner. Never grant owner membership to runtime.
BEGIN;
CREATE SCHEMA eop AUTHORIZATION eop_owner;
REVOKE ALL ON SCHEMA eop FROM PUBLIC;
GRANT USAGE ON SCHEMA eop TO eop_app;
SET LOCAL search_path = eop, pg_catalog;
CREATE FUNCTION eop.current_tenant() RETURNS uuid LANGUAGE sql STABLE SET search_path = pg_catalog AS $$ SELECT NULLIF(current_setting('eop.tenant_id', true), '')::uuid $$;
REVOKE ALL ON FUNCTION eop.current_tenant() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION eop.current_tenant() TO eop_app;
CREATE TABLE tenants (id uuid PRIMARY KEY, name text NOT NULL, status text NOT NULL CHECK (status IN ('active','suspended')), created_at timestamptz NOT NULL DEFAULT now());
ALTER TABLE tenants ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON tenants USING (id=eop.current_tenant()) WITH CHECK (id=eop.current_tenant());
GRANT SELECT ON tenants TO eop_app;
CREATE TABLE sites (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  name text NOT NULL,
  timezone text NOT NULL,
  region text,
  updated_at timestamptz NOT NULL DEFAULT now(),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  PRIMARY KEY (tenant_id,id),
  UNIQUE (tenant_id,name)
);

ALTER TABLE sites ENABLE ROW LEVEL SECURITY;
ALTER TABLE sites FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON sites USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

GRANT SELECT ON sites TO eop_app;

CREATE TABLE users (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  issuer text NOT NULL,
  oidc_subject text NOT NULL,
  display_name text NOT NULL,
  status text NOT NULL CHECK (status IN ('active','disabled')),
  updated_at timestamptz NOT NULL DEFAULT now(),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  PRIMARY KEY (tenant_id,id),
  UNIQUE (tenant_id,issuer,oidc_subject)
);

ALTER TABLE users ENABLE ROW LEVEL SECURITY;
ALTER TABLE users FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON users USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

-- users: no runtime grant until role-specific privileges are reviewed.

CREATE TABLE roles (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  name text NOT NULL,
  permissions jsonb NOT NULL DEFAULT '[]'::jsonb,
  updated_at timestamptz NOT NULL DEFAULT now(),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  PRIMARY KEY (tenant_id,id),
  UNIQUE (tenant_id,name)
);

ALTER TABLE roles ENABLE ROW LEVEL SECURITY;
ALTER TABLE roles FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON roles USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

-- roles: no runtime grant until role-specific privileges are reviewed.

CREATE TABLE role_bindings (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  user_id uuid NOT NULL,
  role_id uuid NOT NULL,
  site_id uuid,
  updated_at timestamptz NOT NULL DEFAULT now(),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,user_id) REFERENCES users(tenant_id,id),
  FOREIGN KEY (tenant_id,role_id) REFERENCES roles(tenant_id,id),
  FOREIGN KEY (tenant_id,site_id) REFERENCES sites(tenant_id,id)
);

ALTER TABLE role_bindings ENABLE ROW LEVEL SECURITY;
ALTER TABLE role_bindings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON role_bindings USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

-- role_bindings: no runtime grant until role-specific privileges are reviewed.

CREATE INDEX role_bindings_ix1 ON role_bindings(tenant_id,user_id);

CREATE INDEX role_bindings_ix2 ON role_bindings(tenant_id,role_id);

CREATE INDEX role_bindings_ix3 ON role_bindings(tenant_id,site_id);

CREATE TABLE assets (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  site_id uuid NOT NULL,
  name text NOT NULL,
  kind text NOT NULL,
  os text,
  criticality smallint NOT NULL CHECK (criticality BETWEEN 1 AND 4),
  status text NOT NULL CHECK (status IN ('active','retired','review')),
  last_seen timestamptz,
  owner_id uuid,
  updated_at timestamptz NOT NULL DEFAULT now(),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,site_id) REFERENCES sites(tenant_id,id),
  FOREIGN KEY (tenant_id,owner_id) REFERENCES users(tenant_id,id)
);

ALTER TABLE assets ENABLE ROW LEVEL SECURITY;
ALTER TABLE assets FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON assets USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

GRANT SELECT ON assets TO eop_app;

CREATE INDEX assets_ix1 ON assets(tenant_id,site_id,status);

CREATE INDEX assets_ix2 ON assets(tenant_id,last_seen);

CREATE INDEX assets_ix3 ON assets(tenant_id,site_id);

CREATE INDEX assets_ix4 ON assets(tenant_id,owner_id);

CREATE TABLE asset_identities (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  asset_id uuid NOT NULL,
  source text NOT NULL,
  external_id text NOT NULL,
  confidence text NOT NULL CHECK (confidence IN ('observed','inferred','verified')),
  observed_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,asset_id) REFERENCES assets(tenant_id,id),
  UNIQUE (tenant_id,source,external_id)
);

ALTER TABLE asset_identities ENABLE ROW LEVEL SECURITY;
ALTER TABLE asset_identities FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON asset_identities USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

GRANT SELECT ON asset_identities TO eop_app;

CREATE INDEX asset_identities_ix1 ON asset_identities(tenant_id,asset_id);

CREATE TABLE devices (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  asset_id uuid NOT NULL,
  status text NOT NULL CHECK (status IN ('pending','active','revoked','quarantined')),
  version text,
  capabilities jsonb NOT NULL DEFAULT '[]'::jsonb,
  last_seen timestamptz,
  policy_revision bigint,
  boot_id uuid,
  spool_depth bigint CHECK (spool_depth >= 0),
  updated_at timestamptz NOT NULL DEFAULT now(),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,asset_id) REFERENCES assets(tenant_id,id)
);

ALTER TABLE devices ENABLE ROW LEVEL SECURITY;
ALTER TABLE devices FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON devices USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

GRANT SELECT ON devices TO eop_app;

CREATE INDEX devices_ix1 ON devices(tenant_id,last_seen);

CREATE INDEX devices_ix2 ON devices(tenant_id,asset_id);

CREATE TABLE device_certificates (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  device_id uuid NOT NULL,
  fingerprint text NOT NULL,
  serial text NOT NULL,
  expires_at timestamptz NOT NULL,
  revoked_at timestamptz,
  updated_at timestamptz NOT NULL DEFAULT now(),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,device_id) REFERENCES devices(tenant_id,id),
  UNIQUE (fingerprint)
);

ALTER TABLE device_certificates ENABLE ROW LEVEL SECURITY;
ALTER TABLE device_certificates FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON device_certificates USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

-- device_certificates: no runtime grant until role-specific privileges are reviewed.

CREATE INDEX device_certificates_ix1 ON device_certificates(tenant_id,device_id);

CREATE TABLE enrollment_tokens (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  site_id uuid NOT NULL,
  digest text NOT NULL CHECK (length(digest)=64 AND digest ~ '^[0-9a-f]+$'),
  expires_at timestamptz NOT NULL,
  used_at timestamptz,
  revoked_at timestamptz,
  updated_at timestamptz NOT NULL DEFAULT now(),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,site_id) REFERENCES sites(tenant_id,id),
  UNIQUE (digest)
);

ALTER TABLE enrollment_tokens ENABLE ROW LEVEL SECURITY;
ALTER TABLE enrollment_tokens FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON enrollment_tokens USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

-- enrollment_tokens: no runtime grant until role-specific privileges are reviewed.

CREATE INDEX enrollment_tokens_ix1 ON enrollment_tokens(tenant_id,site_id);

CREATE TABLE policies (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  name text NOT NULL,
  version bigint NOT NULL CHECK (version > 0),
  document jsonb NOT NULL DEFAULT '{}'::jsonb,
  digest text NOT NULL CHECK (length(digest)=64 AND digest ~ '^[0-9a-f]+$'),
  signature text NOT NULL,
  PRIMARY KEY (tenant_id,id),
  UNIQUE (tenant_id,name,version)
);

ALTER TABLE policies ENABLE ROW LEVEL SECURITY;
ALTER TABLE policies FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON policies USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

-- policies: no runtime grant until role-specific privileges are reviewed.

CREATE TABLE policy_assignments (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  policy_id uuid NOT NULL,
  device_id uuid NOT NULL,
  priority integer NOT NULL DEFAULT 0,
  updated_at timestamptz NOT NULL DEFAULT now(),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,policy_id) REFERENCES policies(tenant_id,id),
  FOREIGN KEY (tenant_id,device_id) REFERENCES devices(tenant_id,id),
  UNIQUE (tenant_id,device_id,policy_id)
);

ALTER TABLE policy_assignments ENABLE ROW LEVEL SECURITY;
ALTER TABLE policy_assignments FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON policy_assignments USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

-- policy_assignments: no runtime grant until role-specific privileges are reviewed.

CREATE INDEX policy_assignments_ix1 ON policy_assignments(tenant_id,policy_id);

CREATE INDEX policy_assignments_ix2 ON policy_assignments(tenant_id,device_id);

CREATE TABLE ingest_receipts (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  device_id uuid NOT NULL,
  batch_id uuid NOT NULL,
  digest text NOT NULL CHECK (length(digest)=64 AND digest ~ '^[0-9a-f]+$'),
  status text NOT NULL CHECK (status IN ('pending','processed','quarantined')),
  received_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,device_id) REFERENCES devices(tenant_id,id),
  UNIQUE (tenant_id,device_id,batch_id)
);

ALTER TABLE ingest_receipts ENABLE ROW LEVEL SECURITY;
ALTER TABLE ingest_receipts FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ingest_receipts USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

-- ingest_receipts: no runtime grant until role-specific privileges are reviewed.

CREATE INDEX ingest_receipts_ix1 ON ingest_receipts(tenant_id,status,received_at);

CREATE INDEX ingest_receipts_ix2 ON ingest_receipts(tenant_id,expires_at);

CREATE INDEX ingest_receipts_ix3 ON ingest_receipts(tenant_id,device_id);

CREATE TABLE processed_events (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  device_id uuid NOT NULL,
  event_id uuid NOT NULL,
  expires_at timestamptz NOT NULL,
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,device_id) REFERENCES devices(tenant_id,id),
  UNIQUE (tenant_id,device_id,event_id)
);

ALTER TABLE processed_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE processed_events FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON processed_events USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

-- processed_events: no runtime grant until role-specific privileges are reviewed.

CREATE INDEX processed_events_ix1 ON processed_events(tenant_id,expires_at);

CREATE INDEX processed_events_ix2 ON processed_events(tenant_id,device_id);

CREATE TABLE outbox (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  event_kind text NOT NULL,
  payload jsonb NOT NULL DEFAULT '{}'::jsonb,
  status text NOT NULL CHECK (status IN ('pending','sent','dead_letter')),
  attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
  next_attempt_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  PRIMARY KEY (tenant_id,id)
);

ALTER TABLE outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE outbox FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON outbox USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

-- outbox: no runtime grant until role-specific privileges are reviewed.

CREATE INDEX outbox_ix1 ON outbox(tenant_id,status,next_attempt_at);

CREATE TABLE inventories (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  asset_id uuid NOT NULL,
  kind text NOT NULL,
  snapshot_rev bigint NOT NULL CHECK (snapshot_rev > 0),
  coverage text NOT NULL CHECK (coverage IN ('complete','partial','unknown')),
  observed_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,asset_id) REFERENCES assets(tenant_id,id),
  UNIQUE (tenant_id,asset_id,kind,snapshot_rev)
);

ALTER TABLE inventories ENABLE ROW LEVEL SECURITY;
ALTER TABLE inventories FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON inventories USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

GRANT SELECT ON inventories TO eop_app;

CREATE INDEX inventories_ix1 ON inventories(tenant_id,asset_id);

CREATE TABLE inventory_items (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  inventory_id uuid NOT NULL,
  item_key text NOT NULL,
  attributes jsonb NOT NULL DEFAULT '{}'::jsonb,
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,inventory_id) REFERENCES inventories(tenant_id,id),
  UNIQUE (tenant_id,inventory_id,item_key)
);

ALTER TABLE inventory_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE inventory_items FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON inventory_items USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

GRANT SELECT ON inventory_items TO eop_app;

CREATE INDEX inventory_items_ix1 ON inventory_items(tenant_id,inventory_id);

CREATE TABLE services (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  name text NOT NULL,
  owner_id uuid,
  criticality smallint NOT NULL CHECK (criticality BETWEEN 1 AND 4),
  health_policy jsonb NOT NULL DEFAULT '{}'::jsonb,
  updated_at timestamptz NOT NULL DEFAULT now(),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,owner_id) REFERENCES users(tenant_id,id),
  UNIQUE (tenant_id,name)
);

ALTER TABLE services ENABLE ROW LEVEL SECURITY;
ALTER TABLE services FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON services USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

GRANT SELECT ON services TO eop_app;

CREATE INDEX services_ix1 ON services(tenant_id,owner_id);

CREATE TABLE service_edges (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  from_id uuid NOT NULL,
  to_id uuid NOT NULL,
  kind text NOT NULL,
  source text NOT NULL,
  observed_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz,
  updated_at timestamptz NOT NULL DEFAULT now(),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,from_id) REFERENCES services(tenant_id,id),
  FOREIGN KEY (tenant_id,to_id) REFERENCES services(tenant_id,id),
  CHECK (from_id <> to_id),
  UNIQUE (tenant_id,from_id,to_id,kind,source)
);

ALTER TABLE service_edges ENABLE ROW LEVEL SECURITY;
ALTER TABLE service_edges FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON service_edges USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

GRANT SELECT ON service_edges TO eop_app;

CREATE INDEX service_edges_ix1 ON service_edges(tenant_id,from_id);

CREATE INDEX service_edges_ix2 ON service_edges(tenant_id,to_id);

CREATE TABLE applications (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  asset_id uuid NOT NULL,
  name text NOT NULL,
  ecosystem text NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,asset_id) REFERENCES assets(tenant_id,id)
);

ALTER TABLE applications ENABLE ROW LEVEL SECURITY;
ALTER TABLE applications FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON applications USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

GRANT SELECT ON applications TO eop_app;

CREATE INDEX applications_ix1 ON applications(tenant_id,asset_id);

CREATE TABLE deployments (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  application_id uuid NOT NULL,
  root_id uuid NOT NULL,
  version text,
  service_id uuid,
  updated_at timestamptz NOT NULL DEFAULT now(),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,application_id) REFERENCES applications(tenant_id,id),
  FOREIGN KEY (tenant_id,service_id) REFERENCES services(tenant_id,id)
);

ALTER TABLE deployments ENABLE ROW LEVEL SECURITY;
ALTER TABLE deployments FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON deployments USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

GRANT SELECT ON deployments TO eop_app;

CREATE INDEX deployments_ix1 ON deployments(tenant_id,application_id);

CREATE INDEX deployments_ix2 ON deployments(tenant_id,service_id);

CREATE TABLE sboms (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  deployment_id uuid NOT NULL,
  digest text NOT NULL CHECK (length(digest)=64 AND digest ~ '^[0-9a-f]+$'),
  format text NOT NULL,
  artifact_ref text NOT NULL,
  observed_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,deployment_id) REFERENCES deployments(tenant_id,id),
  UNIQUE (tenant_id,deployment_id,digest)
);

ALTER TABLE sboms ENABLE ROW LEVEL SECURITY;
ALTER TABLE sboms FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON sboms USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

-- sboms: no runtime grant until role-specific privileges are reviewed.

CREATE INDEX sboms_ix1 ON sboms(tenant_id,deployment_id);

CREATE TABLE software_components (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  sbom_id uuid NOT NULL,
  purl text NOT NULL,
  version text NOT NULL,
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,sbom_id) REFERENCES sboms(tenant_id,id),
  UNIQUE (tenant_id,sbom_id,purl,version)
);

ALTER TABLE software_components ENABLE ROW LEVEL SECURITY;
ALTER TABLE software_components FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON software_components USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

GRANT SELECT ON software_components TO eop_app;

CREATE INDEX software_components_ix1 ON software_components(tenant_id,sbom_id);

CREATE TABLE feed_revisions (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  provider text NOT NULL,
  digest text NOT NULL CHECK (length(digest)=64 AND digest ~ '^[0-9a-f]+$'),
  published_at timestamptz NOT NULL,
  imported_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id,id),
  UNIQUE (tenant_id,provider,digest)
);

ALTER TABLE feed_revisions ENABLE ROW LEVEL SECURITY;
ALTER TABLE feed_revisions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON feed_revisions USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

GRANT SELECT ON feed_revisions TO eop_app;

CREATE TABLE advisories (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  feed_revision_id uuid NOT NULL,
  external_id text NOT NULL,
  affected_ranges jsonb NOT NULL DEFAULT '[]'::jsonb,
  fix text,
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,feed_revision_id) REFERENCES feed_revisions(tenant_id,id),
  UNIQUE (tenant_id,feed_revision_id,external_id)
);

ALTER TABLE advisories ENABLE ROW LEVEL SECURITY;
ALTER TABLE advisories FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON advisories USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

GRANT SELECT ON advisories TO eop_app;

CREATE INDEX advisories_ix1 ON advisories(tenant_id,feed_revision_id);

CREATE TABLE evidence (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  asset_id uuid,
  service_id uuid,
  source_kind text NOT NULL,
  source_ref text NOT NULL,
  digest text NOT NULL CHECK (length(digest)=64 AND digest ~ '^[0-9a-f]+$'),
  observed_at timestamptz NOT NULL,
  quality text NOT NULL CHECK (quality IN ('observed','partial','unknown','stale')),
  sensitivity text NOT NULL,
  summary text NOT NULL,
  expires_at timestamptz,
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,asset_id) REFERENCES assets(tenant_id,id),
  FOREIGN KEY (tenant_id,service_id) REFERENCES services(tenant_id,id),
  CHECK (asset_id IS NOT NULL OR service_id IS NOT NULL)
);

ALTER TABLE evidence ENABLE ROW LEVEL SECURITY;
ALTER TABLE evidence FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON evidence USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

-- evidence: no runtime grant until role-specific privileges are reviewed.

CREATE INDEX evidence_ix1 ON evidence(tenant_id,asset_id,observed_at);

CREATE INDEX evidence_ix2 ON evidence(tenant_id,service_id,observed_at);

CREATE INDEX evidence_ix3 ON evidence(tenant_id,expires_at);

CREATE INDEX evidence_ix4 ON evidence(tenant_id,asset_id);

CREATE INDEX evidence_ix5 ON evidence(tenant_id,service_id);

CREATE TABLE findings (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  asset_id uuid NOT NULL,
  component_id uuid,
  advisory_id uuid NOT NULL,
  evidence_id uuid NOT NULL,
  fingerprint text NOT NULL,
  status text NOT NULL CHECK (status IN ('open','accepted','resolved','stale','unknown')),
  severity text NOT NULL,
  first_seen timestamptz NOT NULL DEFAULT now(),
  last_seen timestamptz NOT NULL DEFAULT now(),
  coverage text NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,asset_id) REFERENCES assets(tenant_id,id),
  FOREIGN KEY (tenant_id,component_id) REFERENCES software_components(tenant_id,id),
  FOREIGN KEY (tenant_id,advisory_id) REFERENCES advisories(tenant_id,id),
  FOREIGN KEY (tenant_id,evidence_id) REFERENCES evidence(tenant_id,id),
  UNIQUE (tenant_id,fingerprint)
);

ALTER TABLE findings ENABLE ROW LEVEL SECURITY;
ALTER TABLE findings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON findings USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

GRANT SELECT ON findings TO eop_app;

CREATE INDEX findings_ix1 ON findings(tenant_id,asset_id,status);

CREATE INDEX findings_ix2 ON findings(tenant_id,status,severity);

CREATE INDEX findings_ix3 ON findings(tenant_id,asset_id);

CREATE INDEX findings_ix4 ON findings(tenant_id,component_id);

CREATE INDEX findings_ix5 ON findings(tenant_id,advisory_id);

CREATE INDEX findings_ix6 ON findings(tenant_id,evidence_id);

CREATE TABLE scan_jobs (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  asset_id uuid NOT NULL,
  profile_id uuid NOT NULL,
  status text NOT NULL CHECK (status IN ('queued','running','succeeded','failed','cancelled','unknown')),
  expires_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,asset_id) REFERENCES assets(tenant_id,id)
);

ALTER TABLE scan_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE scan_jobs FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON scan_jobs USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

GRANT SELECT ON scan_jobs TO eop_app;

CREATE INDEX scan_jobs_ix1 ON scan_jobs(tenant_id,status,created_at);

CREATE INDEX scan_jobs_ix2 ON scan_jobs(tenant_id,asset_id);

CREATE TABLE scan_results (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  scan_id uuid NOT NULL,
  evidence_id uuid NOT NULL,
  coverage text NOT NULL,
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,scan_id) REFERENCES scan_jobs(tenant_id,id),
  FOREIGN KEY (tenant_id,evidence_id) REFERENCES evidence(tenant_id,id)
);

ALTER TABLE scan_results ENABLE ROW LEVEL SECURITY;
ALTER TABLE scan_results FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON scan_results USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

GRANT SELECT ON scan_results TO eop_app;

CREATE INDEX scan_results_ix1 ON scan_results(tenant_id,scan_id);

CREATE INDEX scan_results_ix2 ON scan_results(tenant_id,evidence_id);

CREATE TABLE boot_sessions (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  asset_id uuid NOT NULL,
  boot_id uuid NOT NULL,
  started_at timestamptz NOT NULL,
  ended_at timestamptz,
  classification text NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,asset_id) REFERENCES assets(tenant_id,id),
  UNIQUE (tenant_id,asset_id,boot_id)
);

ALTER TABLE boot_sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE boot_sessions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON boot_sessions USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

GRANT SELECT ON boot_sessions TO eop_app;

CREATE INDEX boot_sessions_ix1 ON boot_sessions(tenant_id,asset_id,started_at);

CREATE INDEX boot_sessions_ix2 ON boot_sessions(tenant_id,asset_id);

CREATE TABLE reliability_events (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  asset_id uuid NOT NULL,
  evidence_id uuid NOT NULL,
  boot_session_id uuid,
  kind text NOT NULL,
  provider text NOT NULL,
  record_ref text NOT NULL,
  observed_at timestamptz NOT NULL,
  signature text,
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,asset_id) REFERENCES assets(tenant_id,id),
  FOREIGN KEY (tenant_id,evidence_id) REFERENCES evidence(tenant_id,id),
  FOREIGN KEY (tenant_id,boot_session_id) REFERENCES boot_sessions(tenant_id,id)
);

ALTER TABLE reliability_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE reliability_events FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON reliability_events USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

GRANT SELECT ON reliability_events TO eop_app;

CREATE INDEX reliability_events_ix1 ON reliability_events(tenant_id,asset_id,observed_at);

CREATE INDEX reliability_events_ix2 ON reliability_events(tenant_id,asset_id);

CREATE INDEX reliability_events_ix3 ON reliability_events(tenant_id,evidence_id);

CREATE INDEX reliability_events_ix4 ON reliability_events(tenant_id,boot_session_id);

CREATE TABLE change_events (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  asset_id uuid NOT NULL,
  evidence_id uuid NOT NULL,
  boot_session_id uuid,
  kind text NOT NULL,
  provider text NOT NULL,
  record_ref text NOT NULL,
  observed_at timestamptz NOT NULL,
  signature text,
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,asset_id) REFERENCES assets(tenant_id,id),
  FOREIGN KEY (tenant_id,evidence_id) REFERENCES evidence(tenant_id,id),
  FOREIGN KEY (tenant_id,boot_session_id) REFERENCES boot_sessions(tenant_id,id)
);

ALTER TABLE change_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE change_events FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON change_events USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

GRANT SELECT ON change_events TO eop_app;

CREATE INDEX change_events_ix1 ON change_events(tenant_id,asset_id,observed_at);

CREATE INDEX change_events_ix2 ON change_events(tenant_id,asset_id);

CREATE INDEX change_events_ix3 ON change_events(tenant_id,evidence_id);

CREATE INDEX change_events_ix4 ON change_events(tenant_id,boot_session_id);

CREATE TABLE incidents (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  asset_id uuid,
  service_id uuid,
  dedup_key text NOT NULL,
  title text NOT NULL,
  severity text NOT NULL,
  status text NOT NULL CHECK (status IN ('open','acknowledged','investigating','verifying','resolved','closed')),
  owner_id uuid,
  opened_at timestamptz NOT NULL DEFAULT now(),
  last_seen timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,asset_id) REFERENCES assets(tenant_id,id),
  FOREIGN KEY (tenant_id,service_id) REFERENCES services(tenant_id,id),
  FOREIGN KEY (tenant_id,owner_id) REFERENCES users(tenant_id,id),
  CHECK (asset_id IS NOT NULL OR service_id IS NOT NULL)
);

ALTER TABLE incidents ENABLE ROW LEVEL SECURITY;
ALTER TABLE incidents FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON incidents USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

GRANT SELECT ON incidents TO eop_app;

CREATE INDEX incidents_ix1 ON incidents(tenant_id,status,last_seen);

CREATE INDEX incidents_ix2 ON incidents(tenant_id,asset_id,last_seen);

CREATE INDEX incidents_ix3 ON incidents(tenant_id,asset_id);

CREATE INDEX incidents_ix4 ON incidents(tenant_id,service_id);

CREATE INDEX incidents_ix5 ON incidents(tenant_id,owner_id);

CREATE TABLE incident_events (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  incident_id uuid NOT NULL,
  actor_id uuid,
  kind text NOT NULL,
  detail jsonb NOT NULL DEFAULT '{}'::jsonb,
  observed_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,incident_id) REFERENCES incidents(tenant_id,id),
  FOREIGN KEY (tenant_id,actor_id) REFERENCES users(tenant_id,id)
);

ALTER TABLE incident_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_events FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON incident_events USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

GRANT SELECT ON incident_events TO eop_app;

CREATE INDEX incident_events_ix1 ON incident_events(tenant_id,incident_id,observed_at);

CREATE INDEX incident_events_ix2 ON incident_events(tenant_id,incident_id);

CREATE INDEX incident_events_ix3 ON incident_events(tenant_id,actor_id);

CREATE TABLE diagnostic_reports (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  incident_id uuid NOT NULL,
  report_rev bigint NOT NULL CHECK (report_rev > 0),
  engine_version text NOT NULL,
  observed_problem text NOT NULL,
  confidence_rationale text NOT NULL,
  missing_evidence jsonb NOT NULL DEFAULT '[]'::jsonb,
  recommendations jsonb NOT NULL DEFAULT '[]'::jsonb,
  verification_plan jsonb NOT NULL DEFAULT '[]'::jsonb,
  verified_by uuid,
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,incident_id) REFERENCES incidents(tenant_id,id),
  FOREIGN KEY (tenant_id,verified_by) REFERENCES users(tenant_id,id),
  UNIQUE (tenant_id,incident_id,report_rev)
);

ALTER TABLE diagnostic_reports ENABLE ROW LEVEL SECURITY;
ALTER TABLE diagnostic_reports FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON diagnostic_reports USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

-- diagnostic_reports: no runtime grant until role-specific privileges are reviewed.

CREATE INDEX diagnostic_reports_ix1 ON diagnostic_reports(tenant_id,incident_id);

CREATE INDEX diagnostic_reports_ix2 ON diagnostic_reports(tenant_id,verified_by);

CREATE TABLE hypotheses (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  report_id uuid NOT NULL,
  rank integer NOT NULL CHECK (rank > 0),
  claim text NOT NULL,
  confidence text NOT NULL CHECK (confidence IN ('unknown','low','moderate','high','confirmed')),
  rationale text NOT NULL,
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,report_id) REFERENCES diagnostic_reports(tenant_id,id),
  UNIQUE (tenant_id,report_id,rank)
);

ALTER TABLE hypotheses ENABLE ROW LEVEL SECURITY;
ALTER TABLE hypotheses FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON hypotheses USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

-- hypotheses: no runtime grant until role-specific privileges are reviewed.

CREATE INDEX hypotheses_ix1 ON hypotheses(tenant_id,report_id);

CREATE TABLE hypothesis_evidence (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  hypothesis_id uuid NOT NULL,
  evidence_id uuid NOT NULL,
  direction text NOT NULL CHECK (direction IN ('supports','contradicts','context')),
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,hypothesis_id) REFERENCES hypotheses(tenant_id,id),
  FOREIGN KEY (tenant_id,evidence_id) REFERENCES evidence(tenant_id,id),
  UNIQUE (tenant_id,hypothesis_id,evidence_id,direction)
);

ALTER TABLE hypothesis_evidence ENABLE ROW LEVEL SECURITY;
ALTER TABLE hypothesis_evidence FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON hypothesis_evidence USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

-- hypothesis_evidence: no runtime grant until role-specific privileges are reviewed.

CREATE INDEX hypothesis_evidence_ix1 ON hypothesis_evidence(tenant_id,hypothesis_id);

CREATE INDEX hypothesis_evidence_ix2 ON hypothesis_evidence(tenant_id,evidence_id);

CREATE TABLE forecasts (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  asset_id uuid NOT NULL,
  metric text NOT NULL,
  algorithm_version text NOT NULL,
  trained_from timestamptz NOT NULL,
  trained_until timestamptz NOT NULL,
  horizon_until timestamptz NOT NULL,
  lower_bound double precision,
  upper_bound double precision,
  status text NOT NULL CHECK (status IN ('active','expired','unknown','withdrawn')),
  expires_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,asset_id) REFERENCES assets(tenant_id,id),
  CHECK (trained_from < trained_until AND trained_until < horizon_until),
  CHECK (lower_bound <= upper_bound)
);

ALTER TABLE forecasts ENABLE ROW LEVEL SECURITY;
ALTER TABLE forecasts FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON forecasts USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

GRANT SELECT ON forecasts TO eop_app;

CREATE INDEX forecasts_ix1 ON forecasts(tenant_id,asset_id,status);

CREATE INDEX forecasts_ix2 ON forecasts(tenant_id,expires_at);

CREATE INDEX forecasts_ix3 ON forecasts(tenant_id,asset_id);

CREATE TABLE resolutions (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  incident_id uuid NOT NULL,
  report_id uuid NOT NULL,
  outcome text NOT NULL,
  verification_from timestamptz NOT NULL,
  verification_until timestamptz NOT NULL,
  verified_by uuid NOT NULL,
  coverage text NOT NULL,
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,incident_id) REFERENCES incidents(tenant_id,id),
  FOREIGN KEY (tenant_id,report_id) REFERENCES diagnostic_reports(tenant_id,id),
  FOREIGN KEY (tenant_id,verified_by) REFERENCES users(tenant_id,id),
  CHECK (verification_from < verification_until)
);

ALTER TABLE resolutions ENABLE ROW LEVEL SECURITY;
ALTER TABLE resolutions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON resolutions USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

GRANT SELECT ON resolutions TO eop_app;

CREATE INDEX resolutions_ix1 ON resolutions(tenant_id,incident_id);

CREATE INDEX resolutions_ix2 ON resolutions(tenant_id,report_id);

CREATE INDEX resolutions_ix3 ON resolutions(tenant_id,verified_by);

CREATE TABLE diagnostic_jobs (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  device_id uuid NOT NULL,
  job_type text NOT NULL,
  params jsonb NOT NULL DEFAULT '{}'::jsonb,
  status text NOT NULL CHECK (status IN ('queued','leased','succeeded','failed','expired','unknown')),
  expires_at timestamptz NOT NULL,
  lease_until timestamptz,
  lease_id uuid,
  updated_at timestamptz NOT NULL DEFAULT now(),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,device_id) REFERENCES devices(tenant_id,id)
);

ALTER TABLE diagnostic_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE diagnostic_jobs FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON diagnostic_jobs USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

-- diagnostic_jobs: no runtime grant until role-specific privileges are reviewed.

CREATE INDEX diagnostic_jobs_ix1 ON diagnostic_jobs(tenant_id,device_id,status);

CREATE INDEX diagnostic_jobs_ix2 ON diagnostic_jobs(tenant_id,device_id);

CREATE TABLE remediation_jobs (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  device_id uuid NOT NULL,
  requested_by uuid NOT NULL,
  runbook_id uuid NOT NULL,
  request_hash text NOT NULL,
  params jsonb NOT NULL DEFAULT '{}'::jsonb,
  status text NOT NULL CHECK (status IN ('proposed','approved','rejected','expired','disabled','unknown')),
  expires_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,device_id) REFERENCES devices(tenant_id,id),
  FOREIGN KEY (tenant_id,requested_by) REFERENCES users(tenant_id,id)
);

ALTER TABLE remediation_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE remediation_jobs FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON remediation_jobs USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

-- remediation_jobs: no runtime grant until role-specific privileges are reviewed.

CREATE INDEX remediation_jobs_ix1 ON remediation_jobs(tenant_id,status,expires_at);

CREATE INDEX remediation_jobs_ix2 ON remediation_jobs(tenant_id,device_id);

CREATE INDEX remediation_jobs_ix3 ON remediation_jobs(tenant_id,requested_by);

CREATE TABLE approvals (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  job_id uuid NOT NULL,
  approver_id uuid NOT NULL,
  request_hash text NOT NULL,
  decision text NOT NULL CHECK (decision IN ('approved','rejected')),
  expires_at timestamptz NOT NULL,
  PRIMARY KEY (tenant_id,id),
  FOREIGN KEY (tenant_id,job_id) REFERENCES remediation_jobs(tenant_id,id),
  FOREIGN KEY (tenant_id,approver_id) REFERENCES users(tenant_id,id),
  UNIQUE (tenant_id,job_id,approver_id)
);

ALTER TABLE approvals ENABLE ROW LEVEL SECURITY;
ALTER TABLE approvals FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON approvals USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

-- approvals: no runtime grant until role-specific privileges are reviewed.

CREATE INDEX approvals_ix1 ON approvals(tenant_id,job_id);

CREATE INDEX approvals_ix2 ON approvals(tenant_id,approver_id);

CREATE TABLE audit_events (
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  actor_kind text NOT NULL,
  actor_id uuid,
  action text NOT NULL,
  object_kind text NOT NULL,
  object_id uuid,
  outcome text NOT NULL,
  request_id uuid NOT NULL,
  occurred_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id,id)
);

ALTER TABLE audit_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_events FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON audit_events USING (tenant_id=eop.current_tenant()) WITH CHECK (tenant_id=eop.current_tenant());

-- audit_events: no runtime grant until role-specific privileges are reviewed.

CREATE INDEX audit_events_ix1 ON audit_events(tenant_id,occurred_at);

CREATE INDEX audit_events_ix2 ON audit_events(tenant_id,object_kind,object_id);

CREATE UNIQUE INDEX incidents_active_dedup ON incidents(tenant_id,dedup_key) WHERE status IN ('open','acknowledged','investigating','verifying');
COMMIT;
