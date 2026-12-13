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

## Selected-code manager hypothesis evidence (current increment)
Existing workspace endpoint reports now include additive `selected_hypothesis_evidence`: exact current same-source selected-code boot and numeric marker IDs, boot observation time, eligible snapshot collected/received timestamps, prior update record references and strictly earlier same-code boot counter-context. Signature-linked directions are filtered before the 32-item display limit, with all input identities still validated. Confirmation checks are advisory. No causal attribution, proof of inspection, or post-request collection completion. Missing, stale, unavailable and unresolved evidence cannot produce supporting rows. No new routes, schema, agent or remediation.

Code: `internal/restartknowledge/selected_hypothesis_evidence.go`, `context_hypotheses.go`, adapter `cmd/eop/selected_hypothesis_evidence.go`, and workspace report integration. Focused local Go 1.23.2 validation: 10 groups / 65 named subtests, 9 new negative cases, go vet and race tests passed on 14 source files. Adapter test authored but not executed. Parent 8591a06500a884ece7b4a6d3e9904ac6727daa92 CI #261 (49170071117) failed, all three jobs had zero executed steps and empty runner names; cause unknown. New cumulative CI not yet verified at commit creation. Production NO-GO.

## Hypothesis confirmation and evidence gaps (current increment)
The additive endpoint `hypothesis_confirmation` report lists specific confirmation checks for selected numeric markers, recurring signatures, CPU/RAM context, Application markers, retained maintenance comparisons and prior update context. Exact endpoint/request/kind collection references are joined from existing validated readiness projections; missing requirements and manual checks remain separate. Same selected code, snapshot collected/received timestamps and matching boot count are required for bounded System context. This is a metadata comparison, not independent record-level proof or confirmation of cause. Reported receipt/review/gap stages never complete a confirmation check. Omitted hypotheses remain explicit; overlapping checks are not unique tasks. Existing HTML/JSON workspace reports render the new section. No new agent, route, schema, automatic request or closure.

Code: `internal/restartknowledge/hypothesis_confirmation.go`, `endpoint_hypothesis_confirmation.go`, report contract and `cmd/eop/fleet_workspace.go`. Focused local Go 1.23.2 validation: 11 groups / 75 named subtests, including 10 new cases, Go vet and race passed on 16 core files. Endpoint join integration test authored, not executed locally. Parent commit 72d6ed5193236e6be8c99f158693f65443b0cf59 CI #262 (49170828000) failed with zero executed steps and empty runner names on all three jobs; cause unknown. Current cumulative CI pending at commit creation. Production NO-GO.
