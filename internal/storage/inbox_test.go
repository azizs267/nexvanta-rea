package storage

import (
	"context"
	"testing"
	"time"
)

func TestEnvelopeValidation(t *testing.T) {
	id:=Identity{"00000000-0000-0000-0000-000000000001","00000000-0000-0000-0000-000000000002"}
	s:=Submission{"performance","00000000-0000-0000-0000-000000000003",time.Now().UTC().Truncate(time.Microsecond),[]byte("{}")}
	if e:=validate(id,s);e!=nil {t.Fatal(e)}
	for _,change:=range []func(*Submission){
		func(s *Submission){s.Stream="unknown"},
		func(s *Submission){s.ID="bad"},
		func(s *Submission){s.CollectedAt=time.Time{}},
		func(s *Submission){s.CollectedAt=s.CollectedAt.Add(time.Nanosecond)},
		func(s *Submission){s.Payload=nil},
		func(s *Submission){s.Payload=make([]byte,MaxPayload+1)},
	} {
		v:=s;change(&v)
		if validate(id,v)==nil {t.Fatal("accepted invalid envelope")}
	}
	if r,e:=(PostgresInbox{}).Accept(context.Background(),id,s);e==nil || r.ID!="" {t.Fatal("receipt without database")}
}
