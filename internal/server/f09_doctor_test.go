package server
import(
 "context"
 "encoding/json"
 "net/http/httptest"
 "path/filepath"
 "strings"
 "sync/atomic"
 "testing"
 "time"

 "github.com/vaibhav/pul/internal/connections"
 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/secret"
 "github.com/vaibhav/pul/internal/sqlstore"
)
func TestF09T03ActualDoctorExpiredMissingAndStoreFailure(t *testing.T){
 t.Setenv("PUL_ADMIN_TOKEN","fixture-operator");t.Setenv("PUL_SECRET_KEY","");t.Setenv("PUL_RECEIPT_LIMIT","2000")
 dir:=t.TempDir();db,err:=sqlstore.Open(context.Background(),"sqlite",filepath.Join(dir,"db.sqlite"));if err!=nil{t.Fatal(err)}
 defer db.Close()
 for _,app:=range []string{"a","b"}{if err:=db.UpsertApp(model.App{ID:app,Status:"active",Environment:"local",TokenHash:model.HashToken("fixture-"+app)});err!=nil{t.Fatal(err)}}
 vault,err:=secret.NewEncryptedFileStore(filepath.Join(dir,"secrets.json"));if err!=nil{t.Fatal(err)}
 var providerCalls atomic.Int32
 broker:=connections.New(vault,func(token string)connections.ScopedConnector{providerCalls.Add(1);return &f05Connector{provider:"github",calls:&providerCalls}})
 for _,tc:=range []struct{id,app string;expires time.Time}{{"github:expired","a",time.Now().Add(-time.Minute)},{"github:active","a",time.Now().Add(time.Hour)},{"github:other","b",time.Now().Add(time.Hour)}}{
  key:="connection/"+tc.id
  raw,_:=json.Marshal(map[string]any{"id":tc.id,"provider":"github","appId":tc.app,"environment":"local","credentialRef":key,"accountId":"fixture-sensitive-account","token":"fixture-secret-token","status":"active","expiresAt":tc.expires})
  if err:=vault.Put(key,raw);err!=nil{t.Fatal(err)}
 }
 s:=NewWithConnections(db,connector.NewRegistry(),broker);h:=s.Handler()
 call:=func(path,role string)*httptest.ResponseRecorder{req:=httptest.NewRequest("GET",path,nil);if role!=""{req.Header.Set("Authorization","Bearer fixture-"+role)};w:=httptest.NewRecorder();h.ServeHTTP(w,req);return w}
 for _,tc:=range []struct{id,detail string}{{"github:expired","credential expired"},{"github:active","named credential configured"},{"github:other","connection missing or not authorized"},{"github:missing","connection missing or not authorized"}}{
  w:=call("/v1/doctor?app=a&connection="+tc.id,"a");if w.Code!=200||!strings.Contains(w.Body.String(),tc.detail){t.Fatal("wrong doctor diagnosis")}
  if strings.Contains(w.Body.String(),"fixture-secret-token")||strings.Contains(w.Body.String(),"fixture-sensitive-account"){t.Fatal("doctor leaked credential or account")}
 }
 if providerCalls.Load()!=0{t.Fatal("doctor invoked provider")}
 if w:=call("/v1/doctor?app=a&connection=github:active","b");w.Code!=401{t.Fatal("cross-app doctor accepted")}
 if w:=call("/ready","");w.Code!=200{t.Fatal("healthy DB not ready")}
 if err:=db.Close();err!=nil{t.Fatal(err)}
 if w:=call("/ready","");w.Code!=503{t.Fatal("closed DB reported ready")}
}
func TestF09StopRequiresLocalOperator(t *testing.T){
 h:=f07Setup(t,"file");var stopped atomic.Int32;h.s.EnableShutdown(func(){stopped.Add(1)})
 call:=func(admin bool,peer string)*httptest.ResponseRecorder{req:=httptest.NewRequest("POST","/v1/runtime/stop",strings.NewReader("{}"));req.RemoteAddr=peer;if admin{req.Header.Set("X-PUL-Admin-Token","fixture-admin")}else{req.Header.Set("Authorization","Bearer app-a")};w:=httptest.NewRecorder();h.handler.ServeHTTP(w,req);return w}
 if w:=call(false,"127.0.0.1:1234");w.Code!=401{t.Fatal("app stop accepted")}
 if w:=call(true,"192.0.2.1:1234");w.Code!=403{t.Fatal("remote stop accepted")}
 if w:=call(true,"127.0.0.1:1234");w.Code!=200||stopped.Load()!=1{t.Fatal("local operator stop failed")}
}
