//go:build freebsd && pathfinder_c1_dev

// pathfinder-c1-sor-dev is the FreeBSD DEVELOPMENT SoR control process.
// It can write ONLY to an explicitly authorized isolated PostgreSQL clone.
// It never changes the populated Pathfinder database or receiver custody.
package main

import (
 "context"
 "errors"
 "flag"
 "fmt"
 "os"
 "os/signal"
 "syscall"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorc1"
)

func main(){
 if err:=run();err!=nil{
  fmt.Fprintln(os.Stderr,"PATHFINDER C1 SOR DEVELOPMENT STOP:",err)
  os.Exit(1)
 }
}
func run()error{
 if os.Geteuid()==0{return errors.New("refuse root; dedicated non-root SoR SQL identity required")}
 flags:=flag.NewFlagSet("pathfinder-c1-sor-dev",flag.ExitOnError)
 receipts:=flags.String("receipt-dir","","SoR-writable nullfs view of dedicated SQL receipt tmpfs")
 sharedGID:=flags.Int("ram-shared-gid",0,"dedicated non-root group shared across both Pathfinder jails")
 archive:=flags.String("frozen-root","","separate read-only original UDM-Pro evidence view inside SoR")
 sensor:=flags.String("sensor-id","","trusted source sensor key")
 uuid:=flags.String("sensor-uuid","","original registered PostgreSQL sensor UUID")
 ram:=flags.String("ram-dir","","SoR read-only nullfs view of host tmpfs")
 pgSocket:=flags.String("postgres-socket","","local PostgreSQL Unix socket directory")
 pgRole:=flags.String("postgres-role","","unprivileged SoR SQL role")
 pgPassfile:=flags.String("postgres-passfile","","optional absolute owner-only PostgreSQL PGPASSFILE; no password in environment")
 psql:=flags.String("psql","/usr/local/bin/psql","absolute PostgreSQL 18 psql binary")
 expectedFiles:=flags.Int("expect-files",0,"exact original source file count")
 expectedRecords:=flags.Int64("expect-records",0,"exact original source record count")
 expectedManifest:=flags.String("expect-manifest-sha256","","pinned original archive SHA-256 fingerprint")
 maxCacheMiB:=flags.Int64("max-original-cache-mib",4096,"maximum frozen original payload bytes retained in MiB, 1-4096")
 flags.Parse(os.Args[1:])
 if flags.NArg()!=0{return errors.New("unexpected positional arguments")}
 if *archive==""||*sensor==""||*uuid==""||*ram==""||*pgSocket==""||
    *pgRole==""||*receipts==""||*sharedGID<1||
    *expectedFiles<1||*expectedRecords<1||*expectedManifest==""{
  return errors.New("SoR original custody, local SQL, RO work RAM, RW receipt RAM and GID are mandatory")
 }
 if *maxCacheMiB<1||*maxCacheMiB>4096{return errors.New("source-cache-MiB must be 1..4096")}
 // SoR performs its OWN read-only capture audit. It must not rely on
 // ingest's claims, and it must not open SQL before proving pinned source.
 audit,err:=sensorc1.AuditFrozen(*archive,*sensor)
 if err!=nil{return fmt.Errorf("C1 SoR original source preflight: %w",err)}
 if audit.Files!=*expectedFiles||audit.Records!=*expectedRecords{
  return fmt.Errorf("C1 SoR source count mismatch files=%d/%d records=%d/%d; SQL connections=0",
   audit.Files,*expectedFiles,audit.Records,*expectedRecords)
 }
 fingerprint,err:=sensorc1.FrozenArchiveFingerprint(audit)
 if err!=nil{return err}
 if fingerprint!=*expectedManifest{
  return errors.New("C1 SoR: original archive manifest differs from pinned source; SQL connections=0")
 }
 fmt.Printf("PATHFINDER_C1_SOR_SOURCE_PREFLIGHT_PASS files=%d records=%d manifest=%s sql_connections=0\n",
  audit.Files,audit.Records,fingerprint)
 if err:=sensorc1.RequireFreeBSDJailRAM(*ram,true);err!=nil{return err}
 if err:=sensorc1.RequireFreeBSDJailRAM(*receipts,false);err!=nil{return err}
 approval:=os.Getenv("PATHFINDER_C1_SQL_CLONE_APPROVED")
 if approval!=sensorc1.CloneWriteAuthorization{
  return errors.New("C1 development SoR clone write authorization absent; do not start")
 }
 original,err:=sensorc1.NewFrozenOriginalReaderWithLimit(*archive,*sensor,*uuid,*maxCacheMiB<<20)
 if err!=nil{return fmt.Errorf("independent frozen original source: %w",err)}
 postgres,err:=sensorc1.NewPGCloneExecutor(sensorc1.PGCloneConfig{
  PSQLBinary:*psql,SocketDirectory:*pgSocket,Database:sensorc1.CloneDatabase,
  Role:*pgRole,PasswordFile:*pgPassfile,WriteAuthorization:approval,
 },nil)
 if err!=nil{return err}
 ctx,stop:=signal.NotifyContext(context.Background(),syscall.SIGTERM,syscall.SIGINT)
 defer stop()
 batches,sourceBytes,limitBytes:=original.CachedSourceStats()
 fmt.Printf("PATHFINDER_C1_SOR_SOURCE_CACHE batches=%d original_source_bytes=%d budget_bytes=%d authoritative=false\n",batches,sourceBytes,limitBytes)
 if err:=postgres.VerifyCloneTarget(ctx);err!=nil{return err}
 processor:=&sensorc1.SoRProcessor{ReadRoot:*ram,Originals:original,SQL:postgres}
 fmt.Printf("PATHFINDER_C1_SOR_DEV_TMPFS_SERVING clone=%s populated_sor_write=false tcp_listeners=0\n",sensorc1.CloneDatabase)
 return sensorc1.ServeRAMWork(ctx,*ram,*receipts,*sharedGID,processor,50*time.Millisecond)
}
