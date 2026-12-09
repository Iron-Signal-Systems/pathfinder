package retention
import("testing";"strings")
func TestParseRetainedRuntime(t *testing.T){
 raw:=`{"retention":{"fast_days":7,"warm_cutoff_days":14,"cold_expiration_enabled":true,"cold_expiration_days":90},"socket":"/tmp","role":"pf_retained_maintenance","fast_tablespace":"pg_default","warm_tablespace":"pf_warm","cold_tablespace":"pf_cold","ahead_days":2,"max_provisions_per_pass":1,"max_moves_per_pass":1,"max_expirations_per_pass":1,"dictionary_keys_per_pass":1000,"demand_candidates_per_pass":128,"demand_provisions_per_pass":1,"poll":"5s","pass_timeout":"50s"}`
 socket,o,e:=ParseRetainedRuntime([]byte(raw));if e!=nil||socket!="/tmp"||o.Policy.FastDays!=7||o.Policy.WarmCutoffDays!=14||o.Policy.ColdExpirationDays!=90{t.Fatal(socket,o,e)}
 custom:=strings.NewReplacer("\"fast_days\":7","\"fast_days\":3","\"warm_cutoff_days\":14","\"warm_cutoff_days\":21","\"cold_expiration_days\":90","\"cold_expiration_days\":180","\"cold_expiration_enabled\":true","\"cold_expiration_enabled\":false","\"pf_warm\"","\"custom_warm\"","\"pf_cold\"","\"custom_cold\"").Replace(raw)
 _,o,e=ParseRetainedRuntime([]byte(custom))
 if e!=nil||o.Policy.FastDays!=3||o.Policy.WarmCutoffDays!=21||o.Policy.ColdExpirationDays!=180||o.Policy.ColdExpirationEnabled||o.Spaces["custom_warm"]!=Warm||o.Spaces["custom_cold"]!=Cold{t.Fatal("custom retention configuration",o,e)}
 for _,bad:=range []string{strings.Replace(raw,"pf_retained_maintenance","postgres",1),strings.Replace(raw,"\"ahead_days\":2,","",1),strings.Replace(raw,"\"ahead_days\":2","\"ahead_days\":2,\"ahead_days\":3",1),strings.Replace(raw,"\"pf_warm\"","\"pg_default\"",1),raw+"{}",strings.Replace(raw,"\"ahead_days\"","\"unknown\"",1)}{if _,_,e=ParseRetainedRuntime([]byte(bad));e==nil{t.Fatal("invalid config accepted",bad)}}
}
