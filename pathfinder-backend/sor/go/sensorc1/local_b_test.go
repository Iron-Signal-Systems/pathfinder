package sensorc1

import "testing"

func TestLocalBJSONExactNumbersAndStructure(t *testing.T){
    for _,tc:=range []struct{a,b string;equal bool}{
        {`{"a":9007199254740993,"b":[1,2]}`,`{"b":[1.0,2e0],"a":9007199254740993}`,true},
        {`{"a":9007199254740993}`,`{"a":9007199254740992}`,false},
        {`{"a":[1,2]}`,`{"a":[2,1]}`,false},
        {`{"a":null}`,`{}`,false},
        {`{"a":1,"a":2}`,`{"a":2}`,true},
    }{
        equal,err:=localJSONEqual([]byte(tc.a),[]byte(tc.b))
        if err!=nil||equal!=tc.equal{t.Fatalf("%s vs %s: %t %v",tc.a,tc.b,equal,err)}
    }
}
