package providers

import("testing";"time")
func TestFreshnessSeparatesRetrievalFromRelease(t *testing.T){
 now:=time.Date(2026,12,6,12,0,0,0,time.UTC);recent:=now.Add(-time.Hour);old:=now.Add(-72*time.Hour)
 f,e:=EvaluateFreshness(now,recent,&old,24*time.Hour,48*time.Hour)
 if e!=nil||f.Retrieval!=Fresh||f.Release!=Stale{t.Fatal(f,e)}
 f,e=EvaluateFreshness(now,recent,nil,24*time.Hour,48*time.Hour)
 if e!=nil||f.Retrieval!=Fresh||f.Release!=Unverified{t.Fatal(f,e)}
 f,e=EvaluateFreshness(now,old,&recent,24*time.Hour,48*time.Hour)
 if e!=nil||f.Retrieval!=Stale||f.Release!=Unverified{t.Fatal(f,e)}
}
