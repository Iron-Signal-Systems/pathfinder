package main

import("bytes";"strings";"testing";"github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/providers";"github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/source")
func TestApprovalSQL(t *testing.T){
 v:=providers.KEVCandidate()
 c:=source.Collection{Provider:v.Provider,Key:v.Collection,Adapter:v.Adapter.Key,Enabled:true,Endpoint:v.Adapter.Endpoint,PolicyRef:"review",CommercialUse:source.Allowed,Redistribution:source.Unknown,ScheduleSeconds:86400,RetrySeconds:86400,TimeoutSeconds:30,MaxBytes:1048576,MaxExpandedBytes:1048576}
 var b bytes.Buffer
 if e:=approvalSQL(&b,c,42,"review'; DROP TABLE test; --",172800,172800);e!=nil{t.Fatal(e)}
 if strings.Contains(b.String(),"DROP TABLE")||!strings.Contains(b.String(),"register_provider_binding")||!strings.Contains(b.String(),"Config SHA256"){t.Fatal(b.String())}
 c.Enabled=false;if e:=approvalSQL(&b,c,42,"review",172800,172800);e==nil{t.Fatal("disabled collection approved")}
}
