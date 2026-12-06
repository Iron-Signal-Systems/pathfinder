package sensorc1

import (
 "errors"
 "fmt"
 "testing"

 "github.com/jackc/pgx/v5/pgconn"
)

func TestLiveRetentionAdmissionDeferral(t *testing.T){
 refusal:=&pgconn.PgError{Code:"23514",Message:"sensor batch outside admitted retention range"}
 for _,e:=range []error{refusal,fmt.Errorf("writer transaction: %w",refusal)}{
  if !liveRetentionBlocked(e){t.Fatalf("retention refusal not recognized: %v",e)}
 }
 for _,e:=range []error{nil,errors.New(refusal.Message),&pgconn.PgError{Code:"23514",Message:"no partition of relation found for row"},&pgconn.PgError{Code:"23503",Message:refusal.Message},&pgconn.PgError{Code:"57014",Message:"canceling statement"}}{
  if liveRetentionBlocked(e){t.Fatalf("unrelated error masked: %v",e)}
 }
}
