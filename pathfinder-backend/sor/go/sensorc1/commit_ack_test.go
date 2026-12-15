package sensorc1

import "testing"

// TestCommitAckExactIdentity retains the validation boundary independently
// of the retired dispatcher, including forged identity and uncertain outcome.
func TestCommitAckExactIdentity(t *testing.T) {
	_, ref, _, b := processorFixture(t)
	ids := []string{b.Batches[0].BatchUUID, b.Batches[1].BatchUUID}
	good := SQLCommitAck{Name: ref.Name, SHA256: ref.SHA256, Stream: ref.Stream,
		Records: ref.Records, BatchUUIDs: ids, Outcome: "committed"}
	if err := validateCommitAck(ref, ids, good); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*SQLCommitAck){
		"outcome": func(a *SQLCommitAck) { a.Outcome = "accepted" },
		"name": func(a *SQLCommitAck) { a.Name += "-wrong" },
		"digest": func(a *SQLCommitAck) { a.SHA256 += "0" },
		"stream": func(a *SQLCommitAck) { a.Stream = "" },
		"count": func(a *SQLCommitAck) { a.Records++ },
		"batch count": func(a *SQLCommitAck) { a.BatchUUIDs = nil },
		"batch identity": func(a *SQLCommitAck) { a.BatchUUIDs[0] = "forged" },
	} {
		t.Run(name, func(t *testing.T) {
			bad := good
			bad.BatchUUIDs = append([]string(nil), good.BatchUUIDs...)
			mutate(&bad)
			if err := validateCommitAck(ref, ids, bad); err == nil {
				t.Fatal("accepted incorrect commit acknowledgement")
			}
		})
	}
}
