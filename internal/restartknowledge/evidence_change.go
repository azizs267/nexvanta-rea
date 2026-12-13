package restartknowledge

import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "regexp"
)

var evidenceContextRE = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Bind the review to its exact projected task, action and signature context,
// plus the eligible System snapshot generation supplied by the server.
// The digest is a change detector, not authentication or causal evidence.
func evidenceContext(w ClusterWorkspace, r FollowupRow) string {
 b,err:=json.Marshal(struct {
  Source string
  Code uint32
  Row FollowupRow
  Generation string
 }{w.Source,w.Code,r,r.EvidenceGeneration})
 if err!=nil{return ""}
 sum:=sha256.Sum256(b)
 return hex.EncodeToString(sum[:])
}
