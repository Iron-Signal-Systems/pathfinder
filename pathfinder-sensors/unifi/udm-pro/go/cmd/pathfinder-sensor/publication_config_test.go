package main

import "testing"

func TestManagedPublicationModeSelection(t *testing.T){
 for _,v:=range []struct{
  lane managedLaneConfig
  link,pipeline,valid bool
 }{
  {managedLaneConfig{},false,false,true},
  {managedLaneConfig{LinkReleases:true},true,false,true},
  {managedLaneConfig{LinkReleases:true,AdmissionWaitMS:1000,AdmissionRetryMS:25},true,false,true},
  {managedLaneConfig{PipelineReleases:true},true,true,false},
  {managedLaneConfig{PipelineReleases:true,AdmissionWaitMS:1000,AdmissionRetryMS:25},true,true,true},
 }{
  if v.lane.linkedPublication()!=v.link||v.lane.PipelineReleases!=v.pipeline||validAdmissionPolicy(v.lane)!=v.valid{t.Fatal(v)}
 }
}
