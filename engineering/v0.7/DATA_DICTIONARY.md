# v0.7 data dictionary
Candidate migration; not executed. All tenant tables have composite PK and FK; immutable tables lack update revision.
| Table | Additional columns | References |
|---|---|---|
| `sites` | `name` text NOT NULL, `timezone` text NOT NULL, `region` text |  |
| `users` | `issuer` text NOT NULL, `oidc_subject` text NOT NULL, `display_name` text NOT NULL, `status` text NOT NULL |  |
| `roles` | `name` text NOT NULL, `permissions` jsonb NOT NULL DEFAULT '[]'::jsonb |  |
| `role_bindings` | `user_id` uuid NOT NULL, `role_id` uuid NOT NULL, `site_id` uuid | user_id → users, role_id → roles, site_id → sites |
| `assets` | `site_id` uuid NOT NULL, `name` text NOT NULL, `kind` text NOT NULL, `os` text, `criticality` smallint NOT NULL, `status` text NOT NULL, `last_seen` timestamptz, `owner_id` uuid | site_id → sites, owner_id → users |
| `asset_identities` | `asset_id` uuid NOT NULL, `source` text NOT NULL, `external_id` text NOT NULL, `confidence` text NOT NULL, `observed_at` timestamptz NOT NULL DEFAULT now() | asset_id → assets |
| `devices` | `asset_id` uuid NOT NULL, `status` text NOT NULL, `version` text, `capabilities` jsonb NOT NULL DEFAULT '[]'::jsonb, `last_seen` timestamptz, `policy_revision` bigint, `boot_id` uuid, `spool_depth` bigint | asset_id → assets |
| `device_certificates` | `device_id` uuid NOT NULL, `fingerprint` text NOT NULL, `serial` text NOT NULL, `expires_at` timestamptz NOT NULL, `revoked_at` timestamptz | device_id → devices |
| `enrollment_tokens` | `site_id` uuid NOT NULL, `digest` text NOT NULL, `expires_at` timestamptz NOT NULL, `used_at` timestamptz, `revoked_at` timestamptz | site_id → sites |
| `policies` | `name` text NOT NULL, `version` bigint NOT NULL, `document` jsonb NOT NULL DEFAULT '{}'::jsonb, `digest` text NOT NULL, `signature` text NOT NULL |  |
| `policy_assignments` | `policy_id` uuid NOT NULL, `device_id` uuid NOT NULL, `priority` integer NOT NULL DEFAULT 0 | policy_id → policies, device_id → devices |
| `ingest_receipts` | `device_id` uuid NOT NULL, `batch_id` uuid NOT NULL, `digest` text NOT NULL, `status` text NOT NULL, `received_at` timestamptz NOT NULL DEFAULT now(), `expires_at` timestamptz NOT NULL | device_id → devices |
| `processed_events` | `device_id` uuid NOT NULL, `event_id` uuid NOT NULL, `expires_at` timestamptz NOT NULL | device_id → devices |
| `outbox` | `event_kind` text NOT NULL, `payload` jsonb NOT NULL DEFAULT '{}'::jsonb, `status` text NOT NULL, `attempts` integer NOT NULL DEFAULT 0, `next_attempt_at` timestamptz NOT NULL DEFAULT now() |  |
| `inventories` | `asset_id` uuid NOT NULL, `kind` text NOT NULL, `snapshot_rev` bigint NOT NULL, `coverage` text NOT NULL, `observed_at` timestamptz NOT NULL DEFAULT now() | asset_id → assets |
| `inventory_items` | `inventory_id` uuid NOT NULL, `item_key` text NOT NULL, `attributes` jsonb NOT NULL DEFAULT '{}'::jsonb | inventory_id → inventories |
| `services` | `name` text NOT NULL, `owner_id` uuid, `criticality` smallint NOT NULL, `health_policy` jsonb NOT NULL DEFAULT '{}'::jsonb | owner_id → users |
| `service_edges` | `from_id` uuid NOT NULL, `to_id` uuid NOT NULL, `kind` text NOT NULL, `source` text NOT NULL, `observed_at` timestamptz NOT NULL DEFAULT now(), `expires_at` timestamptz | from_id → services, to_id → services |
| `applications` | `asset_id` uuid NOT NULL, `name` text NOT NULL, `ecosystem` text NOT NULL | asset_id → assets |
| `deployments` | `application_id` uuid NOT NULL, `root_id` uuid NOT NULL, `version` text, `service_id` uuid | application_id → applications, service_id → services |
| `sboms` | `deployment_id` uuid NOT NULL, `digest` text NOT NULL, `format` text NOT NULL, `artifact_ref` text NOT NULL, `observed_at` timestamptz NOT NULL DEFAULT now() | deployment_id → deployments |
| `software_components` | `sbom_id` uuid NOT NULL, `purl` text NOT NULL, `version` text NOT NULL | sbom_id → sboms |
| `feed_revisions` | `provider` text NOT NULL, `digest` text NOT NULL, `published_at` timestamptz NOT NULL, `imported_at` timestamptz NOT NULL DEFAULT now() |  |
| `advisories` | `feed_revision_id` uuid NOT NULL, `external_id` text NOT NULL, `affected_ranges` jsonb NOT NULL DEFAULT '[]'::jsonb, `fix` text | feed_revision_id → feed_revisions |
| `evidence` | `asset_id` uuid, `service_id` uuid, `source_kind` text NOT NULL, `source_ref` text NOT NULL, `digest` text NOT NULL, `observed_at` timestamptz NOT NULL, `quality` text NOT NULL, `sensitivity` text NOT NULL, `summary` text NOT NULL, `expires_at` timestamptz | asset_id → assets, service_id → services |
| `findings` | `asset_id` uuid NOT NULL, `component_id` uuid, `advisory_id` uuid NOT NULL, `evidence_id` uuid NOT NULL, `fingerprint` text NOT NULL, `status` text NOT NULL, `severity` text NOT NULL, `first_seen` timestamptz NOT NULL DEFAULT now(), `last_seen` timestamptz NOT NULL DEFAULT now(), `coverage` text NOT NULL | asset_id → assets, component_id → software_components, advisory_id → advisories, evidence_id → evidence |
| `scan_jobs` | `asset_id` uuid NOT NULL, `profile_id` uuid NOT NULL, `status` text NOT NULL, `expires_at` timestamptz NOT NULL | asset_id → assets |
| `scan_results` | `scan_id` uuid NOT NULL, `evidence_id` uuid NOT NULL, `coverage` text NOT NULL | scan_id → scan_jobs, evidence_id → evidence |
| `boot_sessions` | `asset_id` uuid NOT NULL, `boot_id` uuid NOT NULL, `started_at` timestamptz NOT NULL, `ended_at` timestamptz, `classification` text NOT NULL | asset_id → assets |
| `reliability_events` | `asset_id` uuid NOT NULL, `evidence_id` uuid NOT NULL, `boot_session_id` uuid, `kind` text NOT NULL, `provider` text NOT NULL, `record_ref` text NOT NULL, `observed_at` timestamptz NOT NULL, `signature` text | asset_id → assets, evidence_id → evidence, boot_session_id → boot_sessions |
| `change_events` | `asset_id` uuid NOT NULL, `evidence_id` uuid NOT NULL, `boot_session_id` uuid, `kind` text NOT NULL, `provider` text NOT NULL, `record_ref` text NOT NULL, `observed_at` timestamptz NOT NULL, `signature` text | asset_id → assets, evidence_id → evidence, boot_session_id → boot_sessions |
| `incidents` | `asset_id` uuid, `service_id` uuid, `dedup_key` text NOT NULL, `title` text NOT NULL, `severity` text NOT NULL, `status` text NOT NULL, `owner_id` uuid, `opened_at` timestamptz NOT NULL DEFAULT now(), `last_seen` timestamptz NOT NULL DEFAULT now() | asset_id → assets, service_id → services, owner_id → users |
| `incident_events` | `incident_id` uuid NOT NULL, `actor_id` uuid, `kind` text NOT NULL, `detail` jsonb NOT NULL DEFAULT '{}'::jsonb, `observed_at` timestamptz NOT NULL DEFAULT now() | incident_id → incidents, actor_id → users |
| `diagnostic_reports` | `incident_id` uuid NOT NULL, `report_rev` bigint NOT NULL, `engine_version` text NOT NULL, `observed_problem` text NOT NULL, `confidence_rationale` text NOT NULL, `missing_evidence` jsonb NOT NULL DEFAULT '[]'::jsonb, `recommendations` jsonb NOT NULL DEFAULT '[]'::jsonb, `verification_plan` jsonb NOT NULL DEFAULT '[]'::jsonb, `verified_by` uuid | incident_id → incidents, verified_by → users |
| `hypotheses` | `report_id` uuid NOT NULL, `rank` integer NOT NULL, `claim` text NOT NULL, `confidence` text NOT NULL, `rationale` text NOT NULL | report_id → diagnostic_reports |
| `hypothesis_evidence` | `hypothesis_id` uuid NOT NULL, `evidence_id` uuid NOT NULL, `direction` text NOT NULL | hypothesis_id → hypotheses, evidence_id → evidence |
| `forecasts` | `asset_id` uuid NOT NULL, `metric` text NOT NULL, `algorithm_version` text NOT NULL, `trained_from` timestamptz NOT NULL, `trained_until` timestamptz NOT NULL, `horizon_until` timestamptz NOT NULL, `lower_bound` double precision, `upper_bound` double precision, `status` text NOT NULL, `expires_at` timestamptz NOT NULL | asset_id → assets |
| `resolutions` | `incident_id` uuid NOT NULL, `report_id` uuid NOT NULL, `outcome` text NOT NULL, `verification_from` timestamptz NOT NULL, `verification_until` timestamptz NOT NULL, `verified_by` uuid NOT NULL, `coverage` text NOT NULL | incident_id → incidents, report_id → diagnostic_reports, verified_by → users |
| `diagnostic_jobs` | `device_id` uuid NOT NULL, `job_type` text NOT NULL, `params` jsonb NOT NULL DEFAULT '{}'::jsonb, `status` text NOT NULL, `expires_at` timestamptz NOT NULL, `lease_until` timestamptz, `lease_id` uuid | device_id → devices |
| `remediation_jobs` | `device_id` uuid NOT NULL, `requested_by` uuid NOT NULL, `runbook_id` uuid NOT NULL, `request_hash` text NOT NULL, `params` jsonb NOT NULL DEFAULT '{}'::jsonb, `status` text NOT NULL, `expires_at` timestamptz NOT NULL | device_id → devices, requested_by → users |
| `approvals` | `job_id` uuid NOT NULL, `approver_id` uuid NOT NULL, `request_hash` text NOT NULL, `decision` text NOT NULL, `expires_at` timestamptz NOT NULL | job_id → remediation_jobs, approver_id → users |
| `audit_events` | `actor_kind` text NOT NULL, `actor_id` uuid, `action` text NOT NULL, `object_kind` text NOT NULL, `object_id` uuid, `outcome` text NOT NULL, `request_id` uuid NOT NULL, `occurred_at` timestamptz NOT NULL DEFAULT now() |  |
