# S8.6.3 — Evidence-prioritized investigation and signature-linked hypotheses (candidate)

Scope: lab administrator diagnostic investigation. This implementation note is supplementary to the immutable release-candidate source of truth, not a change to approved production requirements.

## Latest increment
Extend the existing endpoint hypothesis engine instead of replacing it. The additive context_hypotheses field in unified diagnostics and the existing diagnostic hypotheses endpoint exposes:
- repeated exact nonzero numeric codes across distinct eligible boot anchors;
- sustained CPU/RAM or prior application marker context only when at least two non-overlapping observed windows match the same numeric code;
- later same-code references from validated retained action baseline comparisons, including the reported action revision;
- deterministic review ordering, exact boot record IDs, confirmation checks and omitted counts (32 displayed candidates maximum).

Association conflicts, ambiguous boot anchors and multiple unresolved codes block this additional projection. Native and synthetic context are not joined. Temporal context is not failure onset, driver/hardware identification, causal likelihood, or independent proof of maintenance execution. Existing broad driver, software, power, application and update hypotheses remain separate. No new agent, data stream, schema, LLM, automated remediation or deployment.

## Interfaces
Existing GET /lab/unified-diagnostics/{id} and GET /lab/diagnostic-hypotheses/{id}; additive context_hypotheses. Existing authorized unified diagnostics HTML displays the new section. Workspace endpoint reports link to current endpoint diagnostics and hypotheses (all eligible endpoint source contexts, not a workspace-specific cause).

## Implementation and evidence
Core: internal/restartknowledge/context_hypotheses.go and its tests. Adapter: cmd/eop/context_hypotheses.go and its tests; existing report handlers and HTML updated. Focused local Go 1.23.2 tests on 12 source files: 8 groups, 56 named subtests, including 8 new negative subtests; go vet and race test passed. Adapter and full repository tests not executed locally. Exact tested blobs checked before updating the branch. Direct GitHub checkout failed DNS resolution. Parent commit b120a6ed99e237c8cae1997ff28fcafb22d0baa7 CI run 49169242750 failed with zero executed steps on all three jobs. New commit cumulative CI pending. No claim about failure cause or production acceptance.

See [development tracking register](S8_6_3_DEVELOPMENT_TRACKING.md) for commit lineage and open gates. Schema 18 unchanged. Production NO-GO.
