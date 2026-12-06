package storage

import (
	"context"
	"database/sql"
	"errors"
)

type AuthenticatedInbox interface {
	AcceptCertificate(context.Context,[32]byte,Submission)(Receipt,error)
}

// The HTTP boundary supplies the digest of a verified TLS leaf, not caller input.
// The DB resolves identity and locks its binding in the same receipt transaction.
func (p PostgresInbox) AcceptCertificate(ctx context.Context,fingerprint [32]byte,s Submission)(Receipt,error) {
	var out Receipt
	if err:=validateSubmission(s);err!=nil {return out,err}
	if p.DB==nil {return out,errors.New("storage unavailable")}
	tx,err:=p.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted})
	if err!=nil {return out,err}
	defer tx.Rollback()
	err=tx.QueryRowContext(ctx,`SELECT receipt_id::text,accepted_at,duplicate FROM nexvanta.accept_authenticated_telemetry($1::bytea,$2::text,$3::uuid,$4::timestamptz,$5::bytea)`,fingerprint[:],s.Stream,s.ID,s.CollectedAt.UTC(),s.Payload).Scan(&out.ID,&out.AcceptedAt,&out.Duplicate)
	if err!=nil {return Receipt{},err}
	if err=tx.Commit();err!=nil {return Receipt{},err}
	return out,nil
}

var _ AuthenticatedInbox=PostgresInbox{}
