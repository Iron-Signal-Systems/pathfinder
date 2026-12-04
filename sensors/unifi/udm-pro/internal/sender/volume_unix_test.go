//go:build linux || freebsd || darwin

package sender
import(
 "encoding/binary"
 "errors"
 "os"
 "path/filepath"
 "testing"
)
func TestVolumeBudgetReservationAndCrashRecovery(t *testing.T){
 root,err:=filepath.EvalSymlinks(t.TempDir());if err!=nil{t.Fatal(err)}
 b,err:=OpenVolumeBudget(filepath.Join(root,"budget"),1,volumeOverhead);if err!=nil{t.Fatal(err)}
 dst:=filepath.Join(root,"data");if err=os.Mkdir(dst,0700);err!=nil{t.Fatal(err)}
 free,err:=b.free();if err!=nil{t.Fatal(err)}
 if free<4*volumeOverhead{t.Skip("insufficient test filesystem space")}
 r,err:=b.reserve(dst,volumeOverhead,false);if err!=nil{t.Fatal(err)}
 lock,err:=b.lock();if err!=nil{t.Fatal(err)}
 n,err:=b.liveReservations();lock.Close()
 if err!=nil||n!=2*volumeOverhead{t.Fatal(n,err)}
 // A second independent budget handle must see the same live token.
 peer,err:=OpenVolumeBudget(b.root,b.minFree,b.settlementReserve);if err!=nil{t.Fatal(err)}
 if _,err=peer.reserve(dst,^uint64(0)-volumeOverhead,false);!errors.Is(err,ErrVolumeCapacity){t.Fatal("over-admission",err)}
 if err=r.Release();err!=nil{t.Fatal(err)}
 // Unlocked orphan from a dead process is reclaimed, not charged forever.
 var raw [8]byte;binary.BigEndian.PutUint64(raw[:],volumeOverhead)
 orphan:=filepath.Join(b.root,".reserve-orphan")
 if err=os.WriteFile(orphan,raw[:],0600);err!=nil{t.Fatal(err)}
 lock,err=b.lock();if err!=nil{t.Fatal(err)}
 n,err=b.liveReservations();lock.Close()
 if err!=nil||n!=0{t.Fatal(n,err)}
 if _,err=os.Stat(orphan);!errors.Is(err,os.ErrNotExist){t.Fatal("orphan retained",err)}
 if _,err=OpenVolumeBudget(b.root,2,b.settlementReserve);err==nil{t.Fatal("policy mismatch accepted")}
}
func TestVolumeBudgetProtectsEmergencySettlement(t *testing.T){
 root,err:=filepath.EvalSymlinks(t.TempDir());if err!=nil{t.Fatal(err)}
 b,err:=OpenVolumeBudget(filepath.Join(root,"budget"),1,volumeOverhead);if err!=nil{t.Fatal(err)}
 dst:=filepath.Join(root,"data");if err=os.Mkdir(dst,0700);err!=nil{t.Fatal(err)}
 // Use the actual statfs value, and a very large configured emergency
 // reserve on a separate test authority. No actual space is allocated.
 free,err:=b.free();if err!=nil{t.Fatal(err)}
 if free<8*volumeOverhead{t.Skip("insufficient test filesystem space")}
 q,err:=OpenVolumeBudget(filepath.Join(root,"emergency"),1,^uint64(0)-1);if err!=nil{t.Fatal(err)}
 if r,err:=q.reserve(dst,1,false);!errors.Is(err,ErrVolumeCapacity){r.Release();t.Fatal("normal growth allowed",err)}
 r,err:=q.reserve(dst,1,true);if err!=nil{t.Fatal(err)}
 if err=r.Release();err!=nil{t.Fatal(err)}
}
