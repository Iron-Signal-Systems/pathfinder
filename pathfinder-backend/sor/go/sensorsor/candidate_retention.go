package sensorsor

import (
 "fmt"
 "time"
)

// CandidateObservationCohortOrder returns the parent-first roster.
// The retention branch must consume it after an accepted integration.
func CandidateObservationCohortOrder()[]string{
 return append([]string{"sensor_observation","sensor_dns_question","sensor_dns_record","sensor_enrichment_name"},CandidateControlCopyOrder...)
}

// CandidateObservationExpiryOrder is a proposed child-first ordering,
// not an executable plan. DHCPv6's cyclic FK and partition detach/drop
// behavior must be resolved and tested before enabling expiration.
func CandidateObservationExpiryOrder()[]string{
 names:=CandidateObservationCohortOrder()
 for i,j:=0,len(names)-1;i<j;i,j=i+1,j-1{names[i],names[j]=names[j],names[i]}
 return names
}

// CandidateObservationLeafBudget sizes bounded catalog reads for full
// V7 cohorts plus separately counted conntrack leaves. Explicit margin
// for future provisioned days belongs in days.
func CandidateObservationLeafBudget(days,conntrackLeaves int)(int,bool){
 if days<1||days>3660||conntrackLeaves<0||conntrackLeaves>36600{return 0,false}
 return days*len(CandidateObservationCohortOrder())+conntrackLeaves,true
}

// CandidateControlDependencies mirrors the explicit foreign-key roster.
// DHCPv6 message/option are provisioned together because the deferred
// relay FK references options. Self-FKs require no additional relation.
var candidateControlDependencies=map[string][]string{
 "sensor_observation_vlan_tag":{"sensor_observation_control"},
 "sensor_observation_fragment":{"sensor_observation_control"},
 "sensor_observation_stp":{"sensor_observation_control"},
 "sensor_observation_stp_mstp_instances":{"sensor_observation_stp"},
 "sensor_observation_cdp":{"sensor_observation_control"},
 "sensor_observation_cdp_tlvs":{"sensor_observation_cdp"},
 "sensor_observation_cdp_tlvs_addresses":{"sensor_observation_cdp_tlvs"},
 "sensor_observation_lldp":{"sensor_observation_control"},
 "sensor_observation_lldp_tlvs":{"sensor_observation_lldp"},
 "sensor_observation_dhcp_v4":{"sensor_observation_control"},
 "sensor_observation_dhcp_v4_options":{"sensor_observation_dhcp_v4"},
 "sensor_observation_nd":{"sensor_observation_control"},
 "sensor_observation_nd_options":{"sensor_observation_nd"},
 "sensor_observation_eapol":{"sensor_observation_control"},
 "sensor_observation_radius":{"sensor_observation_control"},
 "sensor_observation_radius_attributes":{"sensor_observation_radius"},
 "sensor_observation_llmnr":{"sensor_observation_control"},
 "sensor_observation_llmnr_questions":{"sensor_observation_llmnr"},
 "sensor_observation_llmnr_records":{"sensor_observation_llmnr"},
 "sensor_observation_llmnr_records_nb_addresses":{"sensor_observation_llmnr_records"},
 "sensor_observation_nbns":{"sensor_observation_control"},
 "sensor_observation_nbns_questions":{"sensor_observation_nbns"},
 "sensor_observation_nbns_records":{"sensor_observation_nbns"},
 "sensor_observation_nbns_records_nb_addresses":{"sensor_observation_nbns_records"},
 "sensor_observation_eigrp":{"sensor_observation_control"},
 "sensor_observation_eigrp_tlvs":{"sensor_observation_eigrp"},
 "sensor_observation_ospf":{"sensor_observation_control"},
 "sensor_observation_igmp":{"sensor_observation_control"},
 "sensor_observation_igmp_groups":{"sensor_observation_igmp"},
 "sensor_observation_lacp":{"sensor_observation_control"},
 "sensor_observation_lacp_tlvs":{"sensor_observation_lacp"},
 "sensor_observation_dhcp_v6":{"sensor_observation_control","sensor_observation_dhcp_v6_option"},
 "sensor_observation_dhcp_v6_option":{"sensor_observation_dhcp_v6"},
}

// CandidateControlDemand closes a set under actual dependencies and emits
// deterministic parent-first COPY/provision order. Unknown names fail
// closed. Empty demand is valid and allocates no control partitions.
func CandidateControlDemand(names []string)([]string,error){
 wanted:=make(map[string]bool,len(names))
 var include func(string)error
 include=func(n string)error{
  if wanted[n]{return nil}
  if _,ok:=candidateControlSchema[n];!ok{return fmt.Errorf("unknown control relation %q",n)}
  wanted[n]=true
  for _,d:=range candidateControlDependencies[n]{if err:=include(d);err!=nil{return err}}
  return nil
 }
 for _,n:=range names{if err:=include(n);err!=nil{return nil,err}}
 out:=make([]string,0,len(wanted))
 for _,n:=range CandidateControlCopyOrder{if wanted[n]{out=append(out,n)}}
 return out,nil
}

// CandidateControlWindowDemand is a bounded maintenance hint from a
// completed projection window, not a new source-validation pass. The
// runtime must not execute DDL here. Callers must retain/retry originals
// when an actual required partition is absent; never drop those records.
func CandidateControlWindowDemand(e *Evidence)(map[time.Time][]string,error){
 if e==nil||!e.IsRelational(){return nil,fmt.Errorf("relational projection required")}
 days:=make(map[time.Time]map[string]bool)
 for name,t:=range e.Tables{
  if _,ok:=candidateControlSchema[name];!ok{continue}
  if t==nil||len(t.Names)<2||t.Names[0]!="observation_at"{return nil,fmt.Errorf("invalid control table %s",name)}
  for _,row:=range t.NativeRows{
   if len(row)!=len(t.Names){return nil,fmt.Errorf("invalid control row width")}
   at,ok:=row[0].(time.Time);if !ok||at.IsZero(){return nil,fmt.Errorf("invalid control timestamp")}
   // Match PostgreSQL's microsecond rounding, including midnight carry.
   // Original ns remain on the base row. Half-even ties match localPGTime.
   ns:=at.Nanosecond();us:=ns/1000;rem:=ns%1000
   if rem>500||rem==500&&us%2!=0{us++}
   rounded:=time.Unix(at.Unix(),int64(us)*1000).UTC()
   day:=time.Date(rounded.Year(),rounded.Month(),rounded.Day(),0,0,0,0,time.UTC)
   if days[day]==nil{days[day]=make(map[string]bool)}
   days[day][name]=true
  }
 }
 out:=make(map[time.Time][]string,len(days))
 for d,set:=range days{
  names:=make([]string,0,len(set));for n:=range set{names=append(names,n)}
  closed,err:=CandidateControlDemand(names);if err!=nil{return nil,err};out[d]=closed
 }
 return out,nil
}

// CandidateControlMissing distinguishes declared members from actual
// catalog leaves. Drift is an error, never an invitation to recreate a
// lost partition. Only genuinely absent, requested members are returned.
func CandidateControlMissing(declared,actual,demand []string)([]string,error){
 expected,err:=CandidateControlDemand(declared);if err!=nil{return nil,err}
 if len(expected)!=len(declared)||!sameCandidateNames(expected,declared){return nil,fmt.Errorf("noncanonical or incomplete declared membership")}
 got,err:=CandidateControlDemand(actual);if err!=nil{return nil,err}
 if len(got)!=len(actual)||!sameCandidateNames(expected,got){return nil,fmt.Errorf("control cohort catalog/membership drift")}
 wanted,err:=CandidateControlDemand(demand);if err!=nil{return nil,err}
 have:=make(map[string]bool,len(expected));for _,n:=range expected{have[n]=true}
 missing:=make([]string,0);for _,n:=range wanted{if !have[n]{missing=append(missing,n)}}
 return missing,nil
}
func sameCandidateNames(a,b []string)bool{
 if len(a)!=len(b){return false};for i,n:=range a{if n!=b[i]{return false}};return true
}
