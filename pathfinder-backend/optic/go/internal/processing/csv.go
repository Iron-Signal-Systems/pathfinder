package processing

import (
 "bufio"
 "errors"
 "io"
)

// CSVFrame returns exact original bytes for one strict RFC-4180 style
// logical record, including CRLF/LF. It never asks encoding/csv to allocate
// an unbounded multiline record. A separate parser validates CSV fields.
func CSVFrame(r *bufio.Reader,max int)([]byte,error){
 if max<1||max>1<<20{return nil,errors.New("invalid CSV record bound")}
 const(start=iota;unquoted;quoted;afterQuote;afterCR)
 state:=start
 var raw []byte
 for {
  part,e:=r.ReadSlice('\n')
  if len(part)>max-len(raw){return nil,errors.New("CSV logical record exceeds byte bound")}
  raw=append(raw,part...)
  for _,b:=range part{
   switch state{
   case start:
    switch b{case '"':state=quoted;case ',':case '\n':return raw,e;case '\r':state=afterCR;default:state=unquoted}
   case unquoted:
    switch b{case '"':return nil,errors.New("quote in unquoted CSV field");case ',':state=start;case '\n':return raw,e;case '\r':state=afterCR}
   case quoted:
    if b=='"'{state=afterQuote}
   case afterQuote:
    switch b{case '"':state=quoted;case ',':state=start;case '\n':return raw,e;case '\r':state=afterCR;default:return nil,errors.New("invalid byte after quoted CSV field")}
   case afterCR:
    if b!='\n'{return nil,errors.New("bare CR in CSV record")}
    return raw,e
   }
  }
  if e==io.EOF{
   if state==quoted||state==afterCR{return nil,errors.New("incomplete CSV record")}
   return raw,io.EOF
  }
  if e!=nil&&e!=bufio.ErrBufferFull{return nil,e}
 }
}
