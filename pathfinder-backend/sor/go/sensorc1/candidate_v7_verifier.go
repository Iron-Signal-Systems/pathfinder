package sensorc1

import(
 "bytes"
 "errors"
 "net/netip"
 "strings"

 "github.com/jackc/pgx/v5/pgtype"
)

// Candidate SQL ordering is determined from the exact composite keys,
// never from insertion order. Every child is bound to the original batch
// through the base observation identity. All names are fixed roster values.
func candidateBQuery(name string,columns []string)(string,error){
 switch name{
 case "sensor_observation","sensor_dns_question","sensor_dns_record","sensor_enrichment_name":
  return localBQuery(name,true)
 }
 if !strings.HasPrefix(name,"sensor_observation_")||len(columns)<2||columns[0]!="observation_at"||columns[1]!="observation_id"{return "",errors.New("V7 B: invalid table roster")}
 selectCols:=make([]string,len(columns))
 order:=[]string{"o.record_ordinal"}
 for i,c:=range columns{
  selectCols[i]="d."+c
  if c=="ordinal_1"||c=="ordinal_2"||c=="message_ordinal"||c=="option_ordinal"{order=append(order,"d."+c)}
 }
 return "SELECT "+strings.Join(selectCols,",")+" FROM pathfinder."+name+" d JOIN pathfinder.sensor_observation o ON d.observation_at=o.observed_at AND d.observation_id=o.observation_id WHERE o.batch_id=$1::text::uuid ORDER BY "+strings.Join(order,","),nil
}

// Array comparison checks order, dimensions and null elements, not
// alternate binary encodings of equivalent empty PostgreSQL arrays.
func candidateArrayDims(d []pgtype.ArrayDimension,n int)bool{
 if n==0{return len(d)==0||len(d)==1&&d[0].Length==0&&d[0].LowerBound==1}
 return len(d)==1&&d[0].LowerBound==1&&int(d[0].Length)==n
}
func candidateBArrayEqual(types *pgtype.Map,oid uint32,val any,raw []byte)(bool,error){
 switch oid{
 case pgtype.ByteaArrayOID:
  want,ok:=val.([][]byte);if !ok{return false,errors.New("V7 B: bytea array type mismatch")}
  var got pgtype.Array[[]byte]
  if err:=types.Scan(oid,pgtype.BinaryFormatCode,raw,&got);err!=nil{return false,err}
  if !got.Valid||len(got.Elements)!=len(want)||!candidateArrayDims(got.Dims,len(want)){return false,nil}
  for i,b:=range got.Elements{if (b==nil)!=(want[i]==nil)||!bytes.Equal(b,want[i]){return false,nil}}
  return true,nil
 case pgtype.InetArrayOID:
  want,ok:=val.([]netip.Addr);if !ok{return false,errors.New("V7 B: inet array type mismatch")}
  var got pgtype.Array[netip.Prefix]
  if err:=types.Scan(oid,pgtype.BinaryFormatCode,raw,&got);err!=nil{return false,err}
  if !got.Valid||len(got.Elements)!=len(want)||!candidateArrayDims(got.Dims,len(want)){return false,nil}
  for i,p:=range got.Elements{if !p.IsValid()||p.Addr()!=want[i]||p.Bits()!=want[i].BitLen(){return false,nil}}
  return true,nil
 case pgtype.Int4ArrayOID:
  want,ok:=val.([]int32);if !ok{return false,errors.New("V7 B: integer array type mismatch")}
  var got pgtype.Array[pgtype.Int4]
  if err:=types.Scan(oid,pgtype.BinaryFormatCode,raw,&got);err!=nil{return false,err}
  if !got.Valid||len(got.Elements)!=len(want)||!candidateArrayDims(got.Dims,len(want)){return false,nil}
  for i,n:=range got.Elements{if !n.Valid||n.Int32!=want[i]{return false,nil}}
  return true,nil
 }
 return false,errors.New("V7 B: unsupported array type")
}
