package server

import(
 "bytes"
 "context"
 "encoding/json"
 "net/http/httptest"
 "net/url"
 "os"
 "path/filepath"
 "strings"
 "sync"
 "time"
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

func TestF04OAuthHTTPBoundary(t *testing.T){
 t.Setenv("PUL_ADMIN_TOKEN","fixture-admin")
 dir:=t.TempDir();st,err:=store.New(filepath.Join(dir,"state.json"));if err!=nil{t.Fatal(err)}
 if err:=st.UpsertApp(model.App{ID:"a",Environment:"local",Status:"active",TokenHash:model.HashToken("app-fixture")});err!=nil{t.Fatal(err)}
 vault,err:=secret.NewEncryptedFileStore(filepath.Join(dir,"secrets.json"));if err!=nil{t.Fatal(err)}
 var counts sync.Map
 m:=connections.New(vault,func(token string)connections.ScopedConnector{return &namedFixture{token:token,counts:&counts}})
 redirect:="http://127.0.0.1:8080/v1/oauth/github/callback"
 if err:=m.ConfigureGitHubOAuth(connections.OAuthConfig{ClientID:"fixture-client",ClientSecret:"fixture-secret",RedirectURI:redirect});err!=nil{t.Fatal(err)}
 h:=NewWithConnections(st,connector.NewRegistry(),m).Handler()
 start:=func(admin bool)*httptest.ResponseRecorder{
  req:=httptest.NewRequest("POST","http://127.0.0.1:8080/v1/oauth/github/start",strings.NewReader(`{"id":"github:work","appId":"a","environment":"local"}`));if admin{req.Header.Set("X-PUL-Admin-Token","fixture-admin")};w:=httptest.NewRecorder();h.ServeHTTP(w,req);return w
 }
 if w:=start(false);w.Code!=401{t.Fatal("unauthenticated OAuth start")}
 w:=start(true);if w.Code!=200{t.Fatalf("OAuth start %d",w.Code)}
 var response connections.OAuthStart;if err:=json.Unmarshal(w.Body.Bytes(),&response);err!=nil{t.Fatal(err)}
 u,err:=url.Parse(response.AuthorizationURL);if err!=nil||u.Query().Get("state")==""{t.Fatal("invalid authorization URL")}
 callback:=redirect+"?code=fixture-code&state="+u.Query().Get("state")
 // No real token exchange: reject forwarded, remote, wrong host and wrong state at HTTP boundary.
 for _,tc:=range []struct{url,remote,forwarded string}{
  {callback,"192.0.2.1:1234",""},
  {callback,"127.0.0.1:1234","for=192.0.2.1"},
  {strings.Replace(callback,"127.0.0.1","localhost",1),"127.0.0.1:1234",""},
  {redirect+"?code=fixture-code&state=wrong","127.0.0.1:1234",""},
 }{
  req:=httptest.NewRequest("GET",tc.url,nil);req.RemoteAddr=tc.remote;if tc.forwarded!=""{req.Header.Set("Forwarded",tc.forwarded)}
  out:=httptest.NewRecorder();h.ServeHTTP(out,req)
  if out.Code!=400||out.Header().Get("Cache-Control")!="no-store"||strings.Contains(out.Body.String(),"fixture-code"){t.Fatal("unsafe callback response")}
 }
 app,_:=st.GetApp("a");app.Status="revoked";if err:=st.UpsertApp(app);err!=nil{t.Fatal(err)}
 req:=httptest.NewRequest("GET",callback,nil);req.RemoteAddr="127.0.0.1:1234"
 out:=httptest.NewRecorder();h.ServeHTTP(out,req);if out.Code!=400{t.Fatal("revoked app callback accepted")}
 list,err:=m.List();if err!=nil||len(list)!=0{t.Fatal("invalid callback created connection")}
}

type tokenAdapterFixture struct{provider,token string}
func(f *tokenAdapterFixture)Provider()string{return f.provider}
func(f *tokenAdapterFixture)Health(context.Context)error{return nil}
func(f *tokenAdapterFixture)Operations()[]model.Operation{op:=map[string]string{"gmail":"email.gmail.search","slack":"chat.slack.post_message"}[f.provider];return []model.Operation{{Name:op,Provider:f.provider,Risk:model.RiskRead,ApprovalDefault:model.ApprovalNone}}}
func(f *tokenAdapterFixture)VerifyIdentity(context.Context)(string,[]string,error){return f.provider+"-account",nil,nil}
func(f *tokenAdapterFixture)Execute(context.Context,model.ExecutionRequest)(map[string]any,error){return map[string]any{"provider":f.provider,"fixture":true},nil}
func TestF04ProviderRoutingAndExplicitVaultMigration(t *testing.T){
 t.Setenv("PUL_ADMIN_TOKEN","fixture-admin");t.Setenv("PUL_ALLOW_LEGACY_GLOBAL_CREDENTIALS","")
 dir:=t.TempDir();st,err:=store.New(filepath.Join(dir,"state.json"));if err!=nil{t.Fatal(err)}
 if err:=st.UpsertApp(model.App{ID:"a",Status:"active",Environment:"local",TokenHash:model.HashToken("app-fixture"),AllowedOperations:[]string{"email.gmail.search","chat.slack.post_message"}});err!=nil{t.Fatal(err)}
 vault,err:=secret.NewEncryptedFileStore(filepath.Join(dir,"secrets.json"));if err!=nil{t.Fatal(err)}
 var counts sync.Map;m:=connections.New(vault,func(token string)connections.ScopedConnector{return &namedFixture{token:token,counts:&counts}})
 for _,p:=range []string{"gmail","slack"}{provider:=p;def:="";if p=="gmail"{def="email.gmail.search"};if err:=m.RegisterTokenProvider(p,def,func(token string)connections.ScopedConnector{return &tokenAdapterFixture{provider:provider,token:token}});err!=nil{t.Fatal(err)}}
 if err:=vault.Put("connector/gmail/token",[]byte("legacy-gmail-fixture"));err!=nil{t.Fatal(err)}
 h:=NewWithConnections(st,connector.NewRegistry(&tokenAdapterFixture{provider:"gmail"},&tokenAdapterFixture{provider:"slack"}),m).Handler()
 call:=func(path string,body any,admin bool)*httptest.ResponseRecorder{b,_:=json.Marshal(body);req:=httptest.NewRequest("POST",path,bytes.NewReader(b));if admin{req.Header.Set("X-PUL-Admin-Token","fixture-admin")}else{req.Header.Set("Authorization","Bearer app-fixture")};w:=httptest.NewRecorder();h.ServeHTTP(w,req);return w}
 payload:=map[string]any{"id":"gmail:work","appId":"a","environment":"local","source":"vault"}
 if w:=call("/v1/connections",payload,false);w.Code!=401{t.Fatal("app migrated global secret")}
 if w:=call("/v1/connections",payload,true);w.Code!=201||strings.Contains(w.Body.String(),"legacy-gmail-fixture"){t.Fatalf("migration failed %d",w.Code)}
 if b,ok,err:=vault.Get("connector/gmail/token");err!=nil||!ok||string(b)!="legacy-gmail-fixture"{t.Fatal("migration altered source")}
 run:=func(op,id,key string)*httptest.ResponseRecorder{input:=map[string]any{"query":"fixture"};if op=="chat.slack.post_message"{input=map[string]any{"channel":"C123","text":"fixture"}};return call("/v1/execute",model.ExecutionRequest{Operation:op,Connection:id,Caller:model.Caller{App:"a"},IdempotencyKey:key,Input:input},false)}
 if w:=run("email.gmail.search","gmail:work","one");w.Code!=200{t.Fatalf("named Gmail failed %d",w.Code)}
 if w:=run("email.gmail.search","","two");w.Code!=403{t.Fatal("implicit legacy dispatch")}
 if w:=run("chat.slack.post_message","gmail:work","three");w.Code!=403{t.Fatal("cross provider dispatch")}
 if w:=call("/v1/connections",map[string]any{"id":"slack:work","appId":"a","environment":"local","token":"slack-fixture"},true);w.Code!=400{t.Fatal("implicit Slack grant accepted")}
 past:=time.Now().Add(-time.Minute)
 if w:=call("/v1/connections",map[string]any{"id":"slack:work","appId":"a","environment":"local","token":"slack-fixture","operations":[]string{"chat.slack.post_message"},"expiresAt":past},true);w.Code!=400{t.Fatal("expired credential accepted")}
 if w:=call("/v1/connections",map[string]any{"id":"slack:work","appId":"a","environment":"local","token":"slack-fixture","operations":[]string{"chat.slack.post_message"}},true);w.Code!=201{t.Fatal("explicit Slack grant rejected")}
 if w:=run("chat.slack.post_message","slack:work","four");w.Code!=200{t.Fatalf("named Slack fixture failed %d",w.Code)}
}
