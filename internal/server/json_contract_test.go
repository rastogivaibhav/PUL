package server
import "testing"
func TestF03CanonicalJSON(t *testing.T){
 for _,raw:=range []string{`{"input":{"a":1,"a":2}}`,`{"input":{"x":9007199254740993}}`,`{"input":{"x":1.0000000000000001}}`,`{} {}`,`{"x":1e999999}`}{if validateExecutionJSON([]byte(raw))==nil{t.Fatalf("accepted %s",raw)}}
 for _,raw:=range []string{`{"input":{"a":0.1,"b":-4.25,"c":2e2}}`,`{"input":[1,2,{"ok":true}]}`}{if err:=validateExecutionJSON([]byte(raw));err!=nil{t.Fatalf("rejected %s: %v",raw,err)}}
}
