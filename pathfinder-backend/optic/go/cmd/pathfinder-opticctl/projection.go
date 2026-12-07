package main
import("bytes";"encoding/hex";"errors";"fmt";"io";"regexp";"strings";"unicode/utf8")
var enrollmentEpoch=regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
func projectionEnrollmentSQL(w io.Writer,authority,scope,epoch,pub,ack,review string)error{
 validKey:=func(s string)bool{b,e:=hex.DecodeString(s);return e==nil&&len(b)==32&&hex.EncodeToString(b)==s&&!bytes.Equal(b,make([]byte,32))}
 if !safeScope.MatchString(authority)||!safeScope.MatchString(scope)||!enrollmentEpoch.MatchString(epoch)||epoch=="00000000-0000-0000-0000-000000000000"||!validKey(pub)||!validKey(ack)||pub==ack||len(review)>512||strings.TrimSpace(review)==""||!utf8.ValidString(review)||strings.ContainsRune(review,0){return errors.New("invalid independent projection enrollment")}
 h:=func(s string)string{return hex.EncodeToString([]byte(s))}
 _,e:=fmt.Fprintf(w,"-- Owner-reviewed enrollment only; binding remains disabled.\n-- Verify publisher pins OPTIC acknowledgment key: %s\nBEGIN;\nDO $guard$ BEGIN IF current_database()<>'pathfinder_optic' OR (SELECT max(revision) FROM optic_runtime.schema_revision) IS DISTINCT FROM 27 THEN RAISE EXCEPTION 'wrong OPTIC enrollment database/revision'; END IF; END $guard$;\nINSERT INTO optic_correlation.projection_binding(authority,scope,epoch,public_key,enabled,review_ref) VALUES(convert_from(decode('%s','hex'),'UTF8'),convert_from(decode('%s','hex'),'UTF8'),'%s'::uuid,decode('%s','hex'),false,convert_from(decode('%s','hex'),'UTF8'));\nCOMMIT;\n",ack,h(authority),h(scope),epoch,pub,h(review))
 return e
}
