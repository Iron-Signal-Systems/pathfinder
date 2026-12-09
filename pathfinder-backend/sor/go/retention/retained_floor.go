package retention
import("context";"errors";"time";"github.com/jackc/pgx/v5";"github.com/jackc/pgx/v5/pgconn")
// Advance the creation floor at most once per UTC day in ordinary
// operation. The cheap read avoids taking the C fence on idle passes.
// Never rewind when policy changes or expiration is disabled.
func advanceRetainedCreationFloor(ctx context.Context,conn *pgx.Conn,p Policy,fixtureNow time.Time)error{
 if !p.ColdExpirationEnabled{return nil}
 if e:=p.Validate();e!=nil{return e}
 var now time.Time;var floor string
 if e:=conn.QueryRow(ctx,"SELECT clock_timestamp(),first_day::text FROM pathfinder_c_retained.creation_floor WHERE singleton").Scan(&now,&floor);e!=nil{return e}
 if !fixtureNow.IsZero(){now=fixtureNow}
 target:=now.UTC().AddDate(0,0,-p.ColdExpirationDays).Truncate(24*time.Hour).Format("2006-01-02")
 if target<=floor{return nil}
 tx,e:=conn.BeginTx(ctx,pgx.TxOptions{IsoLevel:pgx.ReadCommitted});if e!=nil{return e};defer tx.Rollback(context.Background())
 if e=retainedSettings(ctx,tx);e!=nil{return e}
 if fixtureNow.IsZero(){if e=tx.QueryRow(ctx,"SELECT clock_timestamp()").Scan(&now);e!=nil{return e}}
 target=now.UTC().AddDate(0,0,-p.ColdExpirationDays).Truncate(24*time.Hour).Format("2006-01-02")
 if _,e=tx.Exec(ctx,"UPDATE pathfinder_c_retained.creation_floor SET first_day=$1::date WHERE singleton AND first_day<$1::date",target);e!=nil{return e}
 return tx.Commit(ctx)
}
func IsRetainedLateHold(e error)bool{
 var x *pgconn.PgError
 return errors.As(e,&x)&&x.Code=="PFC01"&&x.Message=="retained original intersects permanently unavailable cohort"
}
