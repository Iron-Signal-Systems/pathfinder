// Exact commit-result assertions for isolated clone regression tests only.
package sensorc1

import (
    "errors"
    "fmt"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)

// SQLCommitAck is the exact transaction acknowledgement used by the isolated
// clone regression path. It does not authorize original custody
// retirement in the retained backend. Transport admission is not a commit.
type SQLCommitAck struct {
    Name        string
    SHA256      string
    Stream      sensoringest.Stream
    Records     int
    BatchUUIDs  []string
    Outcome     string // "committed" or "already_committed"
}

func validateCommitAck(ref BundleReference,batchIDs []string,ack SQLCommitAck)error{
    if ack.Outcome!="committed"&&ack.Outcome!="already_committed"{
        return errors.New("C1 SQL dispatch: no durable COMMIT outcome")
    }
    if ack.Name!=ref.Name||ack.SHA256!=ref.SHA256||
       ack.Stream!=ref.Stream||ack.Records!=ref.Records||
       len(ack.BatchUUIDs)!=len(batchIDs){
        return errors.New("C1 SQL dispatch: commit ACK identity/count mismatch")
    }
    for i,id:=range batchIDs {
        if id!=ack.BatchUUIDs[i]{
            return fmt.Errorf("C1 SQL dispatch: commit ACK batch %d mismatch",i)
        }
    }
    return nil
}
