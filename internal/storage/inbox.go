// Package storage defines the candidate production inbox boundary.
// It is not connected to the lab server or agent.
package storage

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"time"
	"eop.local/s1lab/internal/telemetry"
)

const MaxPayload = telemetry.MaxPayload

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type Identity struct {
	TenantID string
	DeviceID string
}

type Submission struct {
	Stream string
	ID string
	CollectedAt time.Time
	Payload []byte
}

type Receipt struct {
	ID string
	AcceptedAt time.Time
	Duplicate bool
}

type Inbox interface {
	Accept(context.Context, Identity, Submission) (Receipt, error)
}

// The caller must derive Identity from authenticated enrollment, never a request body.
// Database driver, connection settings, timeouts and role provisioning belong to
// the composition root; this adapter does not open a connection itself.
type PostgresInbox struct { DB *sql.DB }

func validate(id Identity, s Submission) error {
	if !uuidPattern.MatchString(id.TenantID) || !uuidPattern.MatchString(id.DeviceID) {
		return errors.New("invalid identity")
	}
	return validateSubmission(s)
}

func validateSubmission(s Submission) error {
	if !uuidPattern.MatchString(s.ID) {return errors.New("invalid submission identity")}
	switch s.Stream {
	case "heartbeat","performance","system","application","inventory","drivers","software":
	default: return errors.New("invalid stream")
	}
	if s.CollectedAt.IsZero() || s.CollectedAt.Year()<1 || s.CollectedAt.Year()>9999 || s.CollectedAt.Nanosecond()%1000!=0 || len(s.Payload)==0 || len(s.Payload)>MaxPayload {
		return errors.New("invalid telemetry envelope")
	}
	return nil
}

func (p PostgresInbox) Accept(ctx context.Context,id Identity,s Submission)(Receipt,error) {
	var out Receipt
	if err:=validate(id,s);err!=nil {return out,err}
	if p.DB==nil {return out,errors.New("storage unavailable")}
	tx,err:=p.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted})
	if err!=nil {return out,err}
	defer tx.Rollback()
	err=tx.QueryRowContext(ctx,`SELECT receipt_id::text, accepted_at, duplicate FROM nexvanta.accept_telemetry($1::uuid,$2::uuid,$3::text,$4::uuid,$5::timestamptz,$6::bytea)`,id.TenantID,id.DeviceID,s.Stream,s.ID,s.CollectedAt.UTC(),s.Payload).Scan(&out.ID,&out.AcceptedAt,&out.Duplicate)
	if err!=nil {return Receipt{},err}
	if err=tx.Commit();err!=nil {return Receipt{},err}
	return out,nil
}

var _ Inbox = PostgresInbox{}
