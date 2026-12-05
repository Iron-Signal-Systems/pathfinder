package storage

import (
 "errors"
 "io"
)

// RecordStore is a single producer's complete-record storage boundary.
// A successful Write follows the selected store's documented durability
// contract. Stats is a point-in-time snapshot, not a custody receipt.
type RecordStore interface{
 io.Writer
 Close() error
 Stats() Stats
}

func SelectRecordStore(store RecordStore,options RingOptions)(RecordStore,error){
 if store!=nil{
  if options.Directory!=""||options.Compression!=""||options.MaxBytes!=0||options.MinFreeBytes!=0||options.SegmentBytes!=0{
   return nil,errors.New("managed store cannot be combined with rolling storage")
  }
  return store,nil
 }
 ring,err:=NewRing(options)
 if err!=nil{return nil,err}
 return ring,nil
}
