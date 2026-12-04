# EOP v0.8 deployment engineering package

Start with SOURCE_OF_TRUTH_v0.8.md and DEPLOYMENT_OPERATIONS_v0.8.md. `dependencies.json` is a candidate register, not a release lock. `prior_v0.7` carries the unchanged candidate SQL and OpenAPI files. The only deployable template is an isolated PostgreSQL lab, not the full product. No agent MSI, app containers, or automatic production installer are present.

## Safe lab sequence (administrator-owned disposable VM only)
1. Approve VM and package acquisition. Install supported Docker Engine/Compose through approved OS procedure. Do not run on a production host.
2. Acquire official PostgreSQL 16 image, verify signature/provenance and advisory status, inspect image version/platform and record immutable digest; preload locally. Compose pull policy is never. No real digest is supplied.
3. Create random password file outside repo with restrictive permissions and parent directory ACL. Do not put secret values in env file. Copy lab.env.example to a protected local config file and populate POSTGRES_IMAGE and LAB_PG_PASSWORD_FILE (absolute path). Use trusted shell environment or --env-file, not arbitrary sourced scripts.
4. Run `python3 ops/check_lab.py --image <verified-image-ref> --secret-file <absolute-path>`; validates only format and file metadata. Run `docker compose --env-file <local-config> -f deploy/compose.lab.yaml config --quiet` to validate resolved configuration. Inspect network and volume plan. Confirm project name and volume unique to lab.
5. Only after explicit lab approval: `docker compose --env-file <local-config> -f deploy/compose.lab.yaml up -d`. No host ports published. Check health. Database superuser is for initial lab DBA setup only; provision NOLOGIN owner and restricted runtime roles before migration. The SQL files under /review/migrations are read-only and intentionally NOT auto-executed. Review v0.7 RLS smoke fixture and apply through controlled migration runner (still pending). No live migration or production test.
6. Stop using `docker compose --env-file <local-config> -f deploy/compose.lab.yaml stop`; preserve volume. Destructive cleanup is separately approved and lab-only. 

## Offline checks
`python3 -m unittest discover -s tests -v` runs synthetic configuration checks without Docker. See tests/VALIDATION.md for executed results. Full deployment, image identity/signatures, migration, RLS, recovery and load tests remain pending.
