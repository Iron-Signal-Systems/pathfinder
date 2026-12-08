//go:build linux || freebsd || darwin

package main

import(
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "os"
)

// The producer's own --check-config validates the complete configuration.
// This independent comparison checks the fields that must agree across
// the two separately supervised processes, not capture-specific settings.
func verifyProducerConfig(c Config,path string)error{
 f,err:=os.Open(path);if err!=nil{return err};defer f.Close()
 info,err:=f.Stat();if err!=nil{return err}
 if !info.Mode().IsRegular()||info.Size()<1||info.Size()>256<<10{return errors.New("invalid producer configuration file")}
 var producer struct{
  UploadRegistrationSocket string `json:"upload_registration_socket,omitempty"`
  SensorID string `json:"sensor_id"`
  ObservationSchema string `json:"observation_schema,omitempty"`
  Root string `json:"root"`
  MinFreeBytes uint64 `json:"min_free_bytes"`
  SettlementReserveBytes uint64 `json:"settlement_reserve_bytes"`
  Lanes map[string]struct{ReleaseBytes int64 `json:"release_bytes"`;BatchSafetyBytes int64 `json:"batch_safety_bytes"`} `json:"lanes"`
 }
 dec:=json.NewDecoder(io.LimitReader(f,256<<10))
 if err=dec.Decode(&producer);err!=nil{return err}
 var extra any
 if err=dec.Decode(&extra);err!=io.EOF{return errors.New("trailing producer configuration")}
 version:=producer.ObservationSchema;if version==""{version="6"}
 if producer.UploadRegistrationSocket!=c.UploadRegistrationSocket{return errors.New("producer/sender registration sockets differ")}
 if version!=c.observationVersion(){return errors.New("producer/sender observation schemas differ")}
 if producer.SensorID!=c.SensorID||producer.Root!=c.Root||producer.MinFreeBytes!=c.MinFreeBytes||producer.SettlementReserveBytes!=c.SettlementReserveBytes||len(producer.Lanes)!=len(c.ReleaseBytes){
  return errors.New("producer/sender shared identity, root or volume policy differs")
 }
 for _,stream:=range c.enabledStreams(){
  lane,ok:=producer.Lanes[stream]
  if !ok||lane.ReleaseBytes<=0||lane.ReleaseBytes!=c.ReleaseBytes[stream]{return fmt.Errorf("producer/sender release capacity differs: %s",stream)}
  if lane.BatchSafetyBytes!=0&&(c.BulkBytes<lane.BatchSafetyBytes+(4<<20)+12||c.PoolBytes<c.BulkBytes+(4<<20)){return fmt.Errorf("producer/sender large member requires sufficient streaming container and pool capacity: %s",stream)}
 }
 return nil
}
