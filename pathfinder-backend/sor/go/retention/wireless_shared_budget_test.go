package retention
import "testing"
func TestWirelessSharedBudgets(t *testing.T){
 for n:=0;n<=128;n++{
  a,b:=sharedWiredBudget(n,false),sharedWiredBudget(n,true)
  if a+b!=n||a<b||a-b>1||a<0||b<0{t.Fatal(n,a,b)}
 }
}
