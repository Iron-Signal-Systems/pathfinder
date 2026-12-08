package wirelesssor
import (
 "context"
 "errors"
 "fmt"
 "sort"
 "strings"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/jackc/pgx/v5"
)
func names(v []string)string{return strings.Join(v,",")}
func qualified(prefix string,cols []string)string{v:=make([]string,len(cols));for i,c:=range cols{v[i]=prefix+"."+c};return names(v)}
func with(first string,cols []string)[]string{return append([]string{first},cols...)}
func exec(ctx context.Context,tx pgx.Tx,q string)error{_,e:=tx.Exec(ctx,q);return e}
func copyRows(ctx context.Context,tx pgx.Tx,table string,cols []string,rows [][]any)error{
 if len(rows)==0{return nil}
 n,e:=tx.CopyFrom(ctx,pgx.Identifier{"pg_temp",table},cols,pgx.CopyFromRows(rows))
 if e!=nil{return e};if n!=int64(len(rows)){return errors.New("wireless COPY count mismatch")};return nil
}
func mismatch(ctx context.Context,tx pgx.Tx,q string)error{
 var bad bool;if e:=tx.QueryRow(ctx,q).Scan(&bad);e!=nil{return e};if bad{return ErrConflict};return nil
}

// WriteCandidate stages one window in the caller's original transaction.
// No batch registration, completion marker or proof. Caller MUST rollback
// on any error. Requires read committed, owner of authorized clone, and
// pre-provisioned source partitions. Never performs permanent DDL.
// Reusable temporary stages are transaction-scoped; one call at a time.
func (a *Window[T]) WriteCandidate(ctx context.Context,tx pgx.Tx)error{
 if ctx==nil||tx==nil||len(a.rows)==0{return errors.New("invalid wireless write window")}
 var db,iso,role string
 if e:=tx.QueryRow(ctx,"SELECT current_database(),current_setting('transaction_isolation'),current_user").Scan(&db,&iso,&role);e!=nil{return e}
 if db!="pathfinder_c1_clone"||iso!="read committed"{return errors.New("authorized wireless transaction required")}
 if role!="postgres"{var allowed bool;if e:=tx.QueryRow(ctx,"SELECT has_function_privilege(current_user,'pathfinder.pin_wireless_fact_keys(text,bytea[])','EXECUTE')").Scan(&allowed);e!=nil{return e};if !allowed{return errors.New("wireless writer authority required")}}
 spec:=families[w.Stream[T]()];fact:="pathfinder."+spec.prefix+"_fact";obs:="pathfinder."+spec.prefix+"_observation"
 fc:=with("fact_sha256",spec.fields)
 // Names come exclusively from static compiled roster, not wire fields.
 // Use family-qualified stage names to avoid collisions between streams.
 sf:=spec.prefix+"_stage_f";sn:=spec.prefix+"_stage_n";so:=spec.prefix+"_stage_o"
 stage:=func(name,selectSQL string)error{
  if e:=exec(ctx,tx,"CREATE TEMP TABLE IF NOT EXISTS "+name+" ON COMMIT DROP AS "+selectSQL+" WITH NO DATA");e!=nil{return e}
  return exec(ctx,tx,"TRUNCATE pg_temp."+name)
 }
 if e:=stage(sf,"SELECT "+names(fc)+" FROM "+fact);e!=nil{return e}
 if e:=stage(sn,"SELECT fact_id,fact_sha256 FROM "+fact);e!=nil{return e}
 if e:=stage(so,"SELECT "+names(observationCols)+",NULL::bytea AS fact_sha256 FROM "+obs);e!=nil{return e}
 ordered:=make([]*projectedFact,0,len(a.facts));for _,v:=range a.facts{ordered=append(ordered,v)}
 sort.Slice(ordered,func(i,j int)bool{return string(ordered[i].digest[:])<string(ordered[j].digest[:])})
 facts:=make([][]any,0,len(ordered))
 for _,v:=range ordered{facts=append(facts,append([]any{v.digest[:]},v.scalar...))}
 if e:=copyRows(ctx,tx,sf,fc,facts);e!=nil{return e}
 sfq:="pg_temp."+sf;snq:="pg_temp."+sn;soq:="pg_temp."+so
 // New rows only. Existing immutable dictionary rows are never updated.
 // Unique index serializes competing digest inserts; next statement sees
 // winner under read committed. Ordered keys avoid inversion.
 q:="WITH inserted AS (INSERT INTO "+fact+"("+names(fc)+") SELECT "+names(fc)+" FROM "+sfq+" ORDER BY fact_sha256 ON CONFLICT(fact_sha256) DO NOTHING RETURNING fact_id,fact_sha256) INSERT INTO "+snq+" SELECT * FROM inserted"
 if e:=exec(ctx,tx,q);e!=nil{return e}
 // Pin referenced rows against concurrent maintenance reclamation.
 if role=="postgres"{
  rows,e:=tx.Query(ctx,"SELECT d.fact_id FROM "+fact+" d JOIN "+sfq+" s USING(fact_sha256) ORDER BY d.fact_sha256 FOR KEY SHARE OF d")
  if e!=nil{return e};n:=0;for rows.Next(){var id int64;if e=rows.Scan(&id);e!=nil{rows.Close();return e};n++};e=rows.Err();rows.Close();if e!=nil{return e};if n!=len(ordered){return ErrConflict}
 }else{
  var n int64
  if e:=tx.QueryRow(ctx,"SELECT pathfinder.pin_wireless_fact_keys($1,ARRAY(SELECT fact_sha256 FROM "+sfq+" ORDER BY fact_sha256))",w.Stream[T]()).Scan(&n);e!=nil{return e}
  if n!=int64(len(ordered)){return ErrConflict}
 }
 q="SELECT EXISTS(SELECT 1 FROM "+sfq+" s JOIN "+fact+" d USING(fact_sha256) WHERE ROW("+qualified("s",spec.fields)+") IS DISTINCT FROM ROW("+qualified("d",spec.fields)+"))"
 if e:=mismatch(ctx,tx,q);e!=nil{return e}
 for i,c:=range spec.children{
  ct:="pathfinder."+c.name;st:=fmt.Sprintf("%s_stage_c%d",spec.prefix,i);stq:="pg_temp."+st
  if e:=stage(st,"SELECT NULL::bytea AS fact_sha256,"+names(c.cols)+" FROM "+ct);e!=nil{return e}
  var all [][]any
  for _,v:=range ordered{for _,x:=range v.children[c.name]{all=append(all,append([]any{v.digest[:]},x...))}}
  if e:=copyRows(ctx,tx,st,with("fact_sha256",c.cols),all);e!=nil{return e}
  q="INSERT INTO "+ct+"(fact_id,"+names(c.cols)+") SELECT n.fact_id,"+qualified("s",c.cols)+" FROM "+stq+" s JOIN "+snq+" n USING(fact_sha256)"
  if e:=exec(ctx,tx,q);e!=nil{return e}
  // Bidirectional EXCEPT ALL proves order and multiplicity, including
  // unexpected children for empty/absent source lists.
  want:="SELECT "+names(with("fact_sha256",c.cols))+" FROM "+stq
  got:="SELECT d.fact_sha256,"+qualified("c",c.cols)+" FROM "+ct+" c JOIN "+fact+" d USING(fact_id) JOIN "+sfq+" s USING(fact_sha256)"
  q="SELECT EXISTS(("+want+" EXCEPT ALL "+got+") UNION ALL ("+got+" EXCEPT ALL "+want+"))"
  if e:=mismatch(ctx,tx,q);e!=nil{return e}
 }
 if e:=copyRows(ctx,tx,so,append(append([]string{},observationCols...),"fact_sha256"),a.rows);e!=nil{return e}
 q="INSERT INTO "+obs+"("+names(observationCols)+",fact_id) SELECT "+qualified("s",observationCols)+",d.fact_id FROM "+soq+" s JOIN "+fact+" d USING(fact_sha256)"
 tag,e:=tx.Exec(ctx,q);if e!=nil{return e};if tag.RowsAffected()!=int64(len(a.rows)){return errors.New("wireless observation count mismatch")}
 return nil
}
