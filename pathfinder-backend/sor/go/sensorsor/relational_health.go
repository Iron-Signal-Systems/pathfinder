package sensorsor

import(
 "bytes"
 "encoding/json"
 "fmt"
 "time"
)

type relationalStorageStats struct{
 ActiveBytes uint64 `json:"active_bytes"`
 CompletedBytes uint64 `json:"completed_bytes"`
 CompletedSegments int `json:"completed_segments"`
 CompressedSegments int `json:"compressed_segments"`
 CompressionActive int `json:"compression_active"`
 CompressionBacklog int `json:"compression_backlog"`
 CompressionCompleted uint64 `json:"compression_completed"`
 CompressionFailures uint64 `json:"compression_failures"`
 CompressionMode string `json:"compression_mode"`
 RawCompletedSegments int `json:"raw_completed_segments"`
 RetentionDeletes uint64 `json:"retention_deletes"`
}
type relationalInterfaceStats struct{
 Interface string `json:"interface"`
 DecodeRejected uint64 `json:"decode_rejected"`
 KernelDrops uint64 `json:"kernel_drops"`
 KernelPackets uint64 `json:"kernel_packets"`
 KernelStatisticsStatus string `json:"kernel_statistics_status"`
 KernelTimestampedFrames uint64 `json:"kernel_timestamped_frames"`
 ObservationsDecoded uint64 `json:"observations_decoded"`
 ObservationsQueued uint64 `json:"observations_queued"`
 SocketReceiveBufferBytes int `json:"socket_receive_buffer_bytes"`
 SocketReceiveBufferMode string `json:"socket_receive_buffer_mode"`
 SocketReceiveBufferRequested int `json:"socket_receive_buffer_requested"`
 TimestampControlFailures uint64 `json:"timestamp_control_failures"`
 TimestampMode string `json:"timestamp_mode"`
 UserspaceFrames uint64 `json:"userspace_frames"`
 UserspaceTimestampFallbackFrames uint64 `json:"userspace_timestamp_fallback_frames"`
}
type relationalHealth struct{
 projectionHeader
 ExpectedIntervalSeconds int64 `json:"expected_interval_seconds"`
 Final bool `json:"final"`
 Capture struct{
  StartedAt time.Time `json:"started_at"`
  ObservationsWritten uint64 `json:"observations_written"`
  ObservationsDiscarded uint64 `json:"observations_discarded"`
  WriteFailures uint64 `json:"write_failures"`
  ObservationQueueCapacity int `json:"observation_queue_capacity"`
  ObservationQueueHighWater int `json:"observation_queue_high_water"`
  Interfaces []relationalInterfaceStats `json:"interfaces"`
 } `json:"capture"`
 Conntrack struct{
  Enabled bool `json:"enabled"`
  EventsReceived uint64 `json:"events_received"`
  ReceiveOverruns uint64 `json:"receive_overruns"`
  StartedAt time.Time `json:"started_at"`
  Storage relationalStorageStats `json:"storage"`
 DatagramsTruncated uint64 `json:"datagrams_truncated"`
 DestroyEvents uint64 `json:"destroy_events"`
 EventsWritten uint64 `json:"events_written"`
 MessagesIgnored uint64 `json:"messages_ignored"`
 NewEvents uint64 `json:"new_events"`
 ParseRejected uint64 `json:"parse_rejected"`
 ReceiveErrors uint64 `json:"receive_errors"`
 UpdateEvents uint64 `json:"update_events"`
 WriteFailures uint64 `json:"write_failures"`
 SocketReceiveBufferBytes int `json:"socket_receive_buffer_bytes"`
 SocketReceiveBufferMode string `json:"socket_receive_buffer_mode"`
 SocketReceiveBufferRequested int `json:"socket_receive_buffer_requested"`
 } `json:"conntrack"`
 Identity struct{
  Storage relationalStorageStats `json:"storage"`
 Enabled bool `json:"enabled"`
 IntervalSeconds int64 `json:"interval_seconds"`
 LastSnapshotAt string `json:"last_snapshot_at"`
 ReadFailures uint64 `json:"read_failures"`
 SnapshotsWritten uint64 `json:"snapshots_written"`
 WriteFailures uint64 `json:"write_failures"`
 } `json:"identity"`
 Storage struct{
  Enabled bool `json:"enabled"`
  Stats relationalStorageStats `json:"stats"`
 } `json:"storage"`
 ProducerLifecycle []struct{
  Stream string `json:"stream"`
  State string `json:"state"`
  Since time.Time `json:"since"`
  PressureRetries uint64 `json:"pressure_retries"`
  PressureExpired uint64 `json:"pressure_expired"`
 } `json:"producer_lifecycle"`
}
func(e *Evidence) appendRelationalHealth(ctx Context,segmentOrdinal int64,raw []byte,expectedSensor string)error{
 var r relationalHealth
 d:=json.NewDecoder(bytes.NewReader(raw));d.DisallowUnknownFields()
 if err:=d.Decode(&r);err!=nil{return err}
 if !json.Valid(raw){return fmt.Errorf("invalid complete health JSON")}
 if err:=validateNativeEnvelope("health",raw,expectedSensor,r.projectionHeader,"","");err!=nil{return err}
 at,err:=time.Parse(time.RFC3339Nano,r.ObservedAt)
 if err!=nil||at.IsZero()||r.Capture.StartedAt.IsZero()||r.ExpectedIntervalSeconds<=0{return fmt.Errorf("invalid relational health timestamp or interval")}
 at=at.UTC()
 order:=ctx.StartOrdinal+e.Count
 id:=sourceRecordID(ctx.BatchUUID,order)
 c:=r.Capture;ct:=r.Conntrack;identity:=r.Identity
 row:=[]any{id,ctx.SensorUUID,ctx.BatchUUID,order,segmentOrdinal,at,at.UnixNano(),
  c.StartedAt.UTC().Truncate(time.Microsecond),r.ExpectedIntervalSeconds,r.Final,c.ObservationsWritten,c.ObservationsDiscarded,c.WriteFailures,
  ct.Enabled,ct.EventsReceived,ct.ReceiveOverruns,nil,
  c.StartedAt.Nanosecond(),c.ObservationQueueCapacity,c.ObservationQueueHighWater,c.Interfaces==nil,
  ct.StartedAt.UTC().Truncate(time.Microsecond),ct.StartedAt.Nanosecond(),
  ct.DatagramsTruncated,ct.DestroyEvents,ct.EventsWritten,ct.MessagesIgnored,ct.NewEvents,ct.ParseRejected,ct.ReceiveErrors,ct.UpdateEvents,ct.WriteFailures,ct.SocketReceiveBufferBytes,ct.SocketReceiveBufferMode,ct.SocketReceiveBufferRequested,identity.Enabled,identity.IntervalSeconds,identity.LastSnapshotAt,identity.ReadFailures,identity.SnapshotsWritten,identity.WriteFailures,r.Storage.Enabled,r.ProducerLifecycle!=nil}
 if err=e.add("sensor_health",row...);err!=nil{return err}
 for i,v:=range c.Interfaces{
  if err=e.add("sensor_health_interface",id,i,v.Interface,v.DecodeRejected,v.KernelDrops,v.KernelPackets,v.KernelStatisticsStatus,v.KernelTimestampedFrames,v.ObservationsDecoded,v.ObservationsQueued,v.SocketReceiveBufferBytes,v.SocketReceiveBufferMode,v.SocketReceiveBufferRequested,v.TimestampControlFailures,v.TimestampMode,v.UserspaceFrames,v.UserspaceTimestampFallbackFrames);err!=nil{return err}
 }
 for i,v:=range []relationalStorageStats{r.Storage.Stats,ct.Storage,identity.Storage}{
  if err=e.add("sensor_health_storage",id,i+1,v.ActiveBytes,v.CompletedBytes,v.CompletedSegments,v.CompressedSegments,v.CompressionActive,v.CompressionBacklog,v.CompressionCompleted,v.CompressionFailures,v.CompressionMode,v.RawCompletedSegments,v.RetentionDeletes);err!=nil{return err}
 }
 for i,v:=range r.ProducerLifecycle{
  if err=e.add("sensor_health_lifecycle",id,i,v.Stream,v.State,v.Since.UTC().Truncate(time.Microsecond),v.Since.Nanosecond(),v.PressureRetries,v.PressureExpired);err!=nil{return err}
 }
 if e.Count==0||at.Before(e.First){e.First=at}
 if e.Count==0||at.After(e.Last){e.Last=at}
 e.Count++
 return nil
}
