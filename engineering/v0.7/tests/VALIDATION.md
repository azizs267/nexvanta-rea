# Offline validation report — v0.7

PASS: YAML parsing; 31 unique operation IDs; 36 component schemas checked with Draft 2020-12 meta-schema; 327 local schema references resolved; path parameters and security scheme references consistent.

PASS: synthetic metric batch accepted; 5 negative fixtures rejected (extra tenant_id, wrong kind, negative sequence, empty observations, oversized observations array).

PASS: 43 distinct SQL CREATE TABLE statements; RLS ENABLE/FORCE declarations found for all; referenced table names exist (text inspection only).

NOT RUN: PostgreSQL parsing or execution, database RLS integration tests, full OpenAPI document conformance validator, API handler tests, security penetration tests, benchmark, real endpoint deployment.

Baseline row identifiers preserved: {'FR': 34, 'NFR': 4, 'T': 32, 'UI-T': 20}.
