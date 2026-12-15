package publisher
import("strings";"testing")
const serviceFixture=`{"version":1,"authority":"sor","scope":"optic","epoch":"00000000-0000-4000-8000-000000000001","database":"pathfinder","socket_dir":"/var/run/postgresql","socket_port":5432,"seed_file":"/key/seed","ack_public_key":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","retired_dir":"/source/retired","pending_dir":"/pending","ack_dir":"/ack","completed_dir":"/completed","max_records":2048,"scan_limit":256,"max_sequence":10000,"poll_seconds":1,"timeout_seconds":30}`
func TestServiceConfig(t *testing.T){
 if _,e:=DecodeServiceConfig(strings.NewReader(serviceFixture));e!=nil{t.Fatal(e)}
 for _,bad:=range []string{strings.Replace(serviceFixture,`"version":1`,`"version":1,"version":1`,1),strings.Replace(serviceFixture,`"database":"pathfinder"`,`"database":"pathfinder_optic"`,1),strings.Replace(serviceFixture,`"/completed"`,`"/pending/completed"`,1),strings.Replace(serviceFixture,`"poll_seconds":1`,`"poll_seconds":null`,1),serviceFixture+"{}",strings.Replace(serviceFixture,`"max_records":2048`,`"max_records":4097`,1)}{if _,e:=DecodeServiceConfig(strings.NewReader(bad));e==nil{t.Fatal("invalid config accepted",bad)}}
}
func TestNativePublisherSchemas(t *testing.T){if !supportedSchema("6")||!supportedSchema("7")||supportedSchema("5")||supportedSchema("8"){t.Fatal("unsupported publisher schema")}}
