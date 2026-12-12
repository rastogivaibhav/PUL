package server

import(
 "bytes"
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strings"
 "sync"
 "testing"

 "github.com/vaibhav/pul/internal/connections"
 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/secret"
 "github.com/vaibhav/pul/internal/store"
)
type namedFixture struct{token string; counts *sync.Map}
func(c *namedFixture)Provider()string{return "github"}
func(c *namedFixture)Health(context.Context)error{return nil}
func(c *namedFixture)Operations()[]model.Operation{return []model.Operation{{Name:"repo.github.search_code",Provider:"github",Risk:model.RiskRead,ApprovalDefault:model.ApprovalNone}}}
func(c *namedFixture)VerifyIdentity(context.Context)(string,[]string,error){return strings.Split(c.token,"-")[0],nil,nil}
func(c *namedFixture)Execute(ctx context.Context,req model.ExecutionRequest)(map[string]any,error){c.counts.Store(req.Caller.App,c.token);return map[string]any{"fixture":true},nil}

func TestF04T01T02T05NamedConnections(t *testing.T){
 t.Setenv("PUL_ADMIN_TOKEN","fixture-admin")
 t.Setenv("PUL_ALLOW_LEGACY_GLOBAL_CREDENTIALS","")
 t.Setenv("PUL_ALLOW_LEGACY_TOKENLESS","")
 t.Setenv("PUL_CONNECTOR_GITHUB_TOKEN","legacy-fixture-token")
 dir:=t.TempDir();st,err:=store.New(filepath.Join(dir,"state.json"));if err!=nil{t.Fatal(err)}
 vault,err:=secret.NewEncryptedFileStore(filepath.Join(dir,"secrets.json"));if err!=nil{t.Fatal(err)}
 var counts sync.Map
 factory:=func(token string)connections.ScopedConnector{return &namedFixture{token:token,counts:&counts}}
 manager:=connections.New(vault,factory)
 h:=NewWithConnections(st,connector.NewRegistry(&namedFixture{token:"legacy",counts:&counts}),manager).Handler()
 for _,id:=range []string{"a","b"}{if err:=st.UpsertApp(model.App{ID:id,Environment:"local",Status:"active",TokenHash:model.HashToken("app-"+id),AllowedOperations:[]string{"repo.github.search_code"}});err!=nil{t.Fatal(err)}}
 call:=func(method,path,app string,payload any)*httptest.ResponseRecorder{
  b,_:=json.Marshal(payload);req:=httptest.NewRequest(method,path,bytes.NewReader(b))
  if app==""{req.Header.Set("X-PUL-Admin-Token","fixture-admin")}else{req.Header.Set("Authorization","Bearer app-"+app)}
  w:=httptest.NewRecorder();h.ServeHTTP(w,req);return w
 }
 create:=func(id,app,token string)*httptest.ResponseRecorder{return call("POST","/v1/connections","",map[string]any{"id":id,"appId":app,"environment":"local","token":token})}
 run:=func(app,connection,key string)*httptest.ResponseRecorder{return call("POST","/v1/execute",app,model.ExecutionRequest{Caller:model.Caller{App:app},Operation:"repo.github.search_code",Connection:connection,IdempotencyKey:key,Input:map[string]any{"query":"fixture"}})}
 for _,c:=range []struct{id,app,token string}{{"github:work","a","alice-fixture"},{"github:personal","b","bob-fixture"}}{w:=create(c.id,c.app,c.token);if w.Code!=201||strings.Contains(w.Body.String(),c.token){t.Fatalf("creation failed/leaked: %d",w.Code)}}
 var wg sync.WaitGroup
 for _,c:=range []struct{id,app,token string}{{"github:work","a","alice-fixture"},{"github:personal","b","bob-fixture"}}{wg.Add(1);go func(id,app,token string){defer wg.Done();w:=run(app,id,"first");if w.Code!=200{t.Errorf("call failed %d",w.Code)};got,_:=counts.Load(app);if got!=token{t.Error("credential crossed connection")}}(c.id,c.app,c.token)}
 wg.Wait()
 if w:=run("a","github:personal","cross");w.Code!=403{t.Fatal("cross-principal access allowed")}
 if w:=run("a","github:missing","missing");w.Code!=403{t.Fatal("missing connection used global fallback")}
 if w:=run("a","","implicit");w.Code!=403{t.Fatal("implicit legacy fallback")}
 if w:=call("POST","/v1/connections/github:work/rotate","",map[string]any{"token":"bob-replacement"});w.Code==200{t.Fatal("account changed under same connection")}
 if w:=call("POST","/v1/connections/github:work/rotate","",map[string]any{"token":"alice-replacement"});w.Code!=200{t.Fatal("rotation failed")}
 if w:=run("a","github:work","rotated");w.Code!=200{t.Fatal("rotated request failed")};if got,_:=counts.Load("a");got!="alice-replacement"{t.Fatal("old token used")}
 if w:=call("POST","/v1/connections/github:work/revoke","a",nil);w.Code!=401{t.Fatal("app revoked credential")}
 if w:=call("POST","/v1/connections/github:work/revoke","",nil);w.Code!=200{t.Fatal("revoke failed")}
 if w:=run("a","github:work","revoked");w.Code!=403{t.Fatal("revoked connection executed")}
 if w:=create("github:work","a","alice-new");w.Code==201{t.Fatal("revoked ID reused")}
 if w:=create("github:empty","a","");w.Code==201{t.Fatal("empty token fell back")}
 list:=call("GET","/v1/connections","",nil)
 raw,err:=os.ReadFile(filepath.Join(dir,"secrets.json"));if err!=nil{t.Fatal(err)}
 for _,token:=range []string{"alice-fixture","bob-fixture","alice-replacement","legacy-fixture-token"}{if bytes.Contains(raw,[]byte(token))||strings.Contains(list.Body.String(),token){t.Fatal("credential leaked")}}
 vault2,err:=secret.NewEncryptedFileStore(filepath.Join(dir,"secrets.json"));if err!=nil{t.Fatal(err)}
 restored:=connections.New(vault2,factory);if _,err:=restored.Test(context.Background(),"github:work");err==nil{t.Fatal("revocation lost on restart")}
 if _,err:=restored.Test(context.Background(),"github:personal");err!=nil{t.Fatal("active named connection lost")}
 if w:=call("GET","/v1/connections","b",nil);w.Code!=401{t.Fatal("app read management metadata")}
}
