package main

import (
 "encoding/json"
 "os"
 "path/filepath"
 "testing"
 "github.com/vaibhav/pul/internal/pack"
)
func TestF20OfflineContributorCLI(t *testing.T){
 dir:=t.TempDir()
 src,dst:=filepath.Join(dir,"spec.json"),filepath.Join(dir,"pul.manifest.json")
 raw:=[]byte(`{"openapi":"3.1.0","servers":[{"url":"https://api.example.com"}],"paths":{"/items":{"get":{"operationId":"listItems","responses":{"200":{"description":"ok"}}}}}}`)
 if err:=os.WriteFile(src,raw,0600);err!=nil{t.Fatal(err)}
 if err:=generateOpenAPIFile(src,dst,"fixture");err!=nil{t.Fatal(err)}
 before,err:=os.ReadFile(dst);if err!=nil{t.Fatal(err)}
 var m pack.Manifest;if json.Unmarshal(before,&m)!=nil||len(pack.Validate(m))!=0||len(m.Operations)!=1||m.Operations[0].Operation.ExecutionMode!="catalog_only"{t.Fatal("invalid generated pack")}
 if err:=generateOpenAPIFile(src,dst,"other");err==nil{t.Fatal("overwriting existing pack allowed")}
 after,_:=os.ReadFile(dst);if string(before)!=string(after){t.Fatal("existing pack changed")}
 bad:=filepath.Join(dir,"bad.json");if err:=os.WriteFile(bad,[]byte("{}"),0600);err!=nil{t.Fatal(err)}
 output:=filepath.Join(dir,"bad.manifest.json");if err:=generateOpenAPIFile(bad,output,"fixture");err==nil{t.Fatal("invalid spec accepted")};if _,err:=os.Stat(output);!os.IsNotExist(err){t.Fatal("invalid spec created output")}
}
