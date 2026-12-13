package main

import (
 "encoding/json"
 "context"
 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/connections"
 "github.com/vaibhav/pul/internal/secret"
 "github.com/vaibhav/pul/internal/openapigen"
 "github.com/vaibhav/pul/connectors/rest"
 "os"
 "path/filepath"
 "testing"
 "github.com/vaibhav/pul/internal/pack"
 "github.com/vaibhav/pul/internal/model"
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

func TestF20OperatorInstallation(t *testing.T){
 dir:=t.TempDir();src:=filepath.Join(dir,"spec.json");cfg:=filepath.Join(dir,"review.json")
 raw:=[]byte(`{"openapi":"3.1.0","servers":[{"url":"https://api.example.com"}],"paths":{"/items":{"get":{"operationId":"listItems","responses":{"200":{"description":"ok"}}}}}}`)
 if e:=os.WriteFile(src,raw,0600);e!=nil{t.Fatal(e)}
 m,e:=openapigen.Generate(raw,"fixture");if e!=nil{t.Fatal(e)};digest:=openapigen.ReviewDigest(m)
 if e=installReviewedFile(src,"fixture",digest,cfg);e!=nil{t.Fatal(e)}
 vault,e:=secret.NewEncryptedFileStore(filepath.Join(dir,"vault.json"));if e!=nil{t.Fatal(e)}
 broker:=connections.New(vault,nil);reg:=connector.NewRegistry(rest.New())
 if e=loadReviewedPacks(cfg,reg,broker);e!=nil{t.Fatal(e)}
 c,ok:=reg.ConnectorForOperation("api.fixture.listitems");if !ok||c.Operations()[0].ReviewDigest!=digest{t.Fatal("reviewed operation not installed")}
 if _,e=c.Execute(context.Background(),model.ExecutionRequest{});e==nil{t.Fatal("registry holds executable credential")}
 if e=loadReviewedPacks(cfg,reg,broker);e==nil{t.Fatal("duplicate provider installed")}
 if e=os.WriteFile(src,append(raw,' '),0600);e!=nil{t.Fatal(e)}
 if e=loadReviewedPacks(cfg,connector.NewRegistry(),connections.New(vault,nil));e==nil{t.Fatal("modified source installed")}
}
