package storage

import (
	"context"
	"database/sql"
	"errors"
)

// Reject obvious privileged or mixed-use logins. The operator must still
// provision a dedicated login with no extra direct grants or ownership.
func RequireServiceRole(ctx context.Context,db *sql.DB,role string) error {
	if db==nil || (role!="nexvanta_ingest" && role!="nexvanta_worker") {return errors.New("invalid service role")}
	var allowed bool
	e:=db.QueryRowContext(ctx,`SELECT
	current_user=session_user AND NOT (r.rolsuper OR r.rolcreaterole OR r.rolcreatedb OR r.rolreplication OR r.rolbypassrls)
	AND pg_has_role(session_user,$1::name,'MEMBER')
	AND NOT pg_has_role(session_user,'nexvanta_executor','MEMBER')
 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_roles d WHERE d.rolname='nexvanta_advisory_publisher' AND pg_has_role(session_user,d.oid,'MEMBER'))
 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_roles d WHERE d.rolname='nexvanta_notifier' AND pg_has_role(session_user,d.oid,'MEMBER'))
	AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_roles d WHERE d.rolname='nexvanta_diagnostics' AND pg_has_role(session_user,d.oid,'MEMBER'))
	AND NOT pg_has_role(session_user,'nexvanta_manager','MEMBER')
	AND NOT pg_has_role(session_user,'nexvanta_technician','MEMBER')
	AND NOT pg_has_role(session_user,'nexvanta_viewer','MEMBER')
	AND NOT pg_has_role(session_user,(CASE WHEN $1::name='nexvanta_ingest' THEN 'nexvanta_worker' ELSE 'nexvanta_ingest' END)::name,'MEMBER')
	FROM pg_catalog.pg_roles r WHERE r.rolname=session_user`,role).Scan(&allowed)
	if e!=nil || !allowed{return errors.New("dedicated least-privilege service login required")}
	return nil
}
