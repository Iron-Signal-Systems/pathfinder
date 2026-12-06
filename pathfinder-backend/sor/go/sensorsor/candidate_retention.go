package sensorsor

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
