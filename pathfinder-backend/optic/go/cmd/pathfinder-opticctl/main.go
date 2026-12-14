// pathfinder-opticctl emits deterministic owner approval SQL. It never
// connects to PostgreSQL, contacts a provider, or changes runtime config.
package main

import(
 "encoding/hex"
 "encoding/json"
 "errors"
 "flag"
 "fmt"
 "io"
 "os"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/config"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/pgjournal"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/providers"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/source"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/projection"
)

func main(){if e:=run();e!=nil{fmt.Fprintln(os.Stderr,"OPTIC_CTL:",e);os.Exit(1)}}
func run()error{
 if len(os.Args)<2{return errors.New("usage: pathfinder-opticctl candidates | approval-sql | prepare | projection-key | projection-enrollment-sql")}
 switch os.Args[1]{
 case "projection-key":
  fs:=flag.NewFlagSet("projection-key",flag.ContinueOnError)
  out:=fs.String("out","","new private acknowledgment seed")
  if e:=fs.Parse(os.Args[2:]);e!=nil{return e}
  if fs.NArg()!=0||*out==""||os.Geteuid()==0{return errors.New("run key generation under signing identity with new seed path")}
  pub,e:=projection.CreateSeed(*out);if e!=nil{return e};fmt.Println(pub);return nil
 case "projection-enrollment-sql":
  fs:=flag.NewFlagSet("projection-enrollment-sql",flag.ContinueOnError)
  authority:=fs.String("authority","","reviewed publisher authority")
  scope:=fs.String("scope","","reviewed deployment scope")
  epoch:=fs.String("epoch","","new explicitly assigned epoch UUID")
  pub:=fs.String("publisher-key","","publisher public key hex")
  ack:=fs.String("ack-key","","independent OPTIC acknowledgment public key hex")
  review:=fs.String("review-ref","","owner review reference")
  if e:=fs.Parse(os.Args[2:]);e!=nil{return e}
  if fs.NArg()!=0{return errors.New("unexpected enrollment arguments")}
  return projectionEnrollmentSQL(os.Stdout,*authority,*scope,*epoch,*pub,*ack,*review)
 case "prepare":
  fs:=flag.NewFlagSet("prepare",flag.ContinueOnError)
  foundation:=fs.String("foundation","","foundation JSON")
  template:=fs.String("runtime-template","","fresh runtime template")
  out:=fs.String("out","","new private output directory")
  scope:=fs.String("scope","","deployment scope")
  if e:=fs.Parse(os.Args[2:]);e!=nil{return e}
  if fs.NArg()!=0||*foundation==""||*template==""{return errors.New("foundation and runtime template required")}
  return prepare(*foundation,*template,*out,*scope)
 case "candidates":
  if len(os.Args)!=2{return errors.New("unexpected arguments")}
  return json.NewEncoder(os.Stdout).Encode(providers.Candidates())
 case "approval-sql":
  fs:=flag.NewFlagSet("approval-sql",flag.ContinueOnError)
  foundation:=fs.String("foundation","","foundation JSON")
  runtime:=fs.String("runtime","","runtime JSON")
  collection:=fs.String("collection","","provider/collection")
  policy:=fs.Int64("policy-id",0,"reviewed database policy ID")
  review:=fs.String("review-ref","","review reference")
  retrieval:=fs.Int("retrieval-max-age",172800,"maximum retrieval age seconds")
  release:=fs.Int("release-max-age",172800,"maximum provider release age seconds")
  if e:=fs.Parse(os.Args[2:]);e!=nil{return e}
  if fs.NArg()!=0||*foundation==""||*runtime==""||*collection==""{return errors.New("configuration and collection required")}
  f,e:=os.Open(*foundation);if e!=nil{return e};fc,e:=config.Decode(f);f.Close();if e!=nil{return e}
  f,e=os.Open(*runtime);if e!=nil{return e};rc,e:=config.DecodeRuntime(f,fc,providers.Adapters());f.Close();if e!=nil{return e}
  if _,e=providers.EnabledProfiles(rc.Collections);e!=nil{return e}
  for _,c:=range rc.Collections{if c.Provider+"/"+c.Key==*collection{return approvalSQL(os.Stdout,c,*policy,*review,*retrieval,*release)}}
  return errors.New("collection not configured")
 default:return errors.New("unknown opticctl command")
 }
}
func approvalSQL(w io.Writer,c source.Collection,policy int64,review string,retrieval,release int)error{
 if !c.Enabled||policy<1||len(review)<1||len(review)>512||retrieval<c.ScheduleSeconds||retrieval>5184000||release<60||release>5184000{return errors.New("invalid reviewed approval inputs")}
 var profile string
 for _,v:=range providers.Candidates(){if v.Provider==c.Provider&&v.Collection==c.Key{profile=v.Profile;break}}
 if e:=providers.ValidateBinding(c,profile);e!=nil{return e}
 data,e:=json.Marshal(c);if e!=nil{return e}
 digest,e:=pgjournal.ConfigDigest(c);if e!=nil{return e}
 // Hex encoding avoids interpolating untrusted SQL literals.
 _,e=fmt.Fprintf(w,"-- Reviewed owner approval only; service must be stopped.\n-- Config SHA256: %x\nBEGIN;\nSELECT optic_runtime.register_provider_binding(decode('%s','hex'),%d,convert_from(decode('%s','hex'),'UTF8'),convert_from(decode('%s','hex'),'UTF8'),%d,%d);\nCOMMIT;\n",digest,hex.EncodeToString(data),policy,hex.EncodeToString([]byte(profile)),hex.EncodeToString([]byte(review)),retrieval,release)
 return e
}
