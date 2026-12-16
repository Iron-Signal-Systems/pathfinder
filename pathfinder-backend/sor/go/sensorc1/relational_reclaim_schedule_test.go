package sensorc1

import (
 "context"
 "errors"
 "testing"

 "github.com/jackc/pgx/v5/pgconn"
)

func TestAdaptiveReclaimTransientClassification(t *testing.T){
 for _,e:=range []error{context.DeadlineExceeded,&pgconn.PgError{Code:"08006"},&pgconn.PgError{Code:"57P01"}}{if !reclaimTransient(e){t.Fatal(e)}}
 for _,e:=range []error{errors.New("proof mismatch"),&pgconn.PgError{Code:"23514"},&pgconn.PgError{Code:"P0001"}}{if reclaimTransient(e){t.Fatal(e)}}
}
