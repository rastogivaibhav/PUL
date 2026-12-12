package server

import(
 "context"
 "encoding/json"
 "net/http/httptest"
 "path/filepath"
 "strings"
 "sync"
 "sync/atomic"
 "testing"
 "time"

 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/connections"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/secret"
 "github.com/vaibhav/pul/internal/sqlstore"
 "github.com/vaibhav/pul/internal/store"
)

type f05Connector struct{calls *atomic.Int32; provider string}
func(c *f05Connector)Provider()string{return c.provider}
func(c *f05Connector)Health(context.Context)error{return nil}
func(c *f05Connector)VerifyIdentity(context.Context)(string,[]string,error){return "fixture-account",nil,nil}
func(c *f05Connector)Operations()[]model.Operation{
 if c.provider=="slack"{return []model.Operation{{Name:"chat.slack.post_message",Provider:"slack",Risk:model.RiskExternalWrite,ApprovalDefault:model.ApprovalRequired}}}
 return []model.Operation{
 {Name:"repo.github.create_issue",Provider:"github",Risk:model.RiskWrite,ApprovalDefault:model.ApprovalRequired},
 {Name:"repo.github.comment_issue",Provider:"github",Risk:model.RiskExternalWrite,ApprovalDefault:model.ApprovalRequired},
 {Name:"repo.github.search_code",Provider:"github",Risk:model.RiskRead,ApprovalDefault:model.ApprovalNone},
 }
}
func(c *f05Connector)Execute(context.Context,model.ExecutionRequest)(map[string]any,error){c.calls.Add(1);return map[string]any{"fixture":true},nil}

type f05Harness struct{st StoreAPI;s *Server;calls atomic.Int32;broker *connections.Manager}
func f05Setup(t *testing.T,sqlite bool)*f05Harness{
 t.Helper();t.Setenv("PUL_ADMIN_TOKEN","fixture-operator");t.Setenv("PUL_ALLOW_LEGACY_GLOBAL_CREDENTIALS","");t.Setenv("PUL_SECRET_KEY","");t.Setenv("PUL_REQUIRE_LIVE","")
 h:=&f05Harness{};dir:=t.TempDir()
 if sqlite{db,err:=sqlstore.Open(context.Background(),"sqlite",filepath.Join(dir,"pul.sqlite"));if err!=nil{t.Fatal(err)};t.Cleanup(func(){db.Close()});h.st=db}else{st,err:=store.New(filepath.Join(dir,"state.json"));if err!=nil{t.Fatal(err)};h.st=st}
 app:=model.App{ID:"a",Environment:"local",Status:"active",TokenHash:model.HashToken("fixture-app"),AllowedOperations:[]string{"repo.github.create_issue","repo.github.comment_issue","repo.github.search_code","chat.slack.post_message"}}
 if err:=h.st.UpsertApp(app);err!=nil{t.Fatal(err)}
 vault,err:=secret.NewEncryptedFileStore(filepath.Join(dir,"secrets.json"));if err!=nil{t.Fatal(err)}
 h.broker=connections.New(vault,func(string)connections.ScopedConnector{return &f05Connector{calls:&h.calls,provider:"github"}})
 if err=h.broker.RegisterTokenProvider("slack","",func(string)connections.ScopedConnector{return &f05Connector{calls:&h.calls,provider:"slack"}});err!=nil{t.Fatal(err)}
 for _,spec:=range []connections.Connection{
 {ID:"github:work",Provider:"github",AppID:"a",Environment:"local",Operations:[]string{"repo.github.create_issue","repo.github.comment_issue","repo.github.search_code"}},
 {ID:"slack:work",Provider:"slack",AppID:"a",Environment:"local",Operations:[]string{"chat.slack.post_message"}},
 }{if _,err=h.broker.Create(context.Background(),spec,"fixture-provider");err!=nil{t.Fatal(err)}}
 h.s=NewWithConnections(h.st,connector.NewRegistry(&f05Connector{calls:&h.calls,provider:"github"},&f05Connector{calls:&h.calls,provider:"slack"}),h.broker)
 return h
}
func(h *f05Harness) call(path,body,role string)*httptest.ResponseRecorder{
 req:=httptest.NewRequest("POST",path,strings.NewReader(body))
 if role=="admin"{req.Header.Set("X-PUL-Admin-Token","fixture-operator")}else if role=="app"{req.Header.Set("Authorization","Bearer fixture-app")}else if role=="overlap"{req.Header.Set("X-PUL-Admin-Token","fixture-app")}
 w:=httptest.NewRecorder();h.s.Handler().ServeHTTP(w,req);return w
}
func(h *f05Harness) run(t *testing.T,op,conn,key string,input map[string]any,want int)model.ExecutionResult{
 t.Helper();b,_:=json.Marshal(model.ExecutionRequest{Operation:op,Connection:conn,Caller:model.Caller{App:"a"},Input:input,IdempotencyKey:key});w:=h.call("/v1/execute",string(b),"app")
 if w.Code!=want{t.Fatalf("execute got %d want %d: %s",w.Code,want,w.Body.String())}
 var result model.ExecutionResult;if err:=json.Unmarshal(w.Body.Bytes(),&result);err!=nil{t.Fatal(err)};return result
}
func(h *f05Harness) pending(t *testing.T,key string)model.ExecutionResult{return h.run(t,"repo.github.create_issue","github:work",key,map[string]any{"owner":"Example","repo":"Checkout","title":"fixture"},202)}
func(h *f05Harness) decide(id,action,body,role string)*httptest.ResponseRecorder{return h.call("/v1/approvals/"+id+"/"+action,body,role)}
func TestF05T01UnknownRulesFailClosed(t *testing.T){
 h:=f05Setup(t,true)
 for _,raw:=range []string{
 `[{"effect":"allow","operation":"repo.github.create_issue","resources":{"unknown":"x"}}]`,
 `[{"effect":"grant","operation":"repo.github.create_issue"}]`,
 `[{"effect":"allow","operation":"repo.github.search_code","resources":{"repository":"example/checkout"}}]`,
 `[{"effect":"allow","operation":"unknown"}]`,
 `[{"effect":"allow","operation":"repo.github.create_issue","unexpected":true}]`,
 `[{"effect":"allow","operation":"repo.github.create_issue","connection":"slack:work"}]`,
 }{if w:=h.call("/v1/apps/a/policy",raw,"admin");w.Code!=400{t.Fatalf("invalid rule accepted %d %s",w.Code,raw)}}
 if w:=h.call("/v1/apps/a/policy",`[]`,"app");w.Code!=401{t.Fatal("self grant")}
 if w:=h.call("/v1/apps/a/policy",`[]`,"admin");w.Code!=200{t.Fatal("empty deny all rejected")}
 h.run(t,"repo.github.create_issue","github:work","empty",map[string]any{"owner":"Example","repo":"Checkout","title":"fixture"},403)
 if h.calls.Load()!=0{t.Fatal("denied request dispatched")}
}
func TestF05T02SelfApprovalReplayAndCancel(t *testing.T){
 h:=f05Setup(t,false)
 p:=h.pending(t,"first")
 if w:=h.decide(p.ApprovalID,"approve","","app");w.Code!=401{t.Fatal("self approval accepted")}
 t.Setenv("PUL_ADMIN_TOKEN","fixture-app")
 if w:=h.decide(p.ApprovalID,"approve","","overlap");w.Code!=401{t.Fatal("overlapping operator credential accepted")}
 t.Setenv("PUL_ADMIN_TOKEN","fixture-operator")
 if w:=h.decide(p.ApprovalID,"approve",`{"input":{"title":"changed"}}`,"admin");w.Code!=400{t.Fatal("replacement input accepted")}
 if w:=h.decide(p.ApprovalID,"approve","{}","admin");w.Code!=200{t.Fatalf("approval failed %d %s",w.Code,w.Body.String())}
 if w:=h.decide(p.ApprovalID,"approve","","admin");w.Code!=409{t.Fatal("approval replay accepted")}
 p=h.pending(t,"cancel")
 if w:=h.decide(p.ApprovalID,"cancel","","admin");w.Code!=200{t.Fatal("cancel failed")}
 if w:=h.decide(p.ApprovalID,"approve","","admin");w.Code!=409{t.Fatal("cancelled approval replay")}
 if h.calls.Load()!=1{t.Fatalf("unexpected calls %d",h.calls.Load())}
}
func TestF05T03ChangedInputsExpiryAndRevokedGrant(t *testing.T){
 for _,scenario:=range []string{"input","expiry","grant","connection","policy","build","old-unbound"}{t.Run(scenario,func(t *testing.T){
 h:=f05Setup(t,true);p:=h.pending(t,"pending");a,ok:=h.st.GetApproval(p.ApprovalID);if !ok{t.Fatal("missing approval")}
 switch scenario{
 case "input":a.Input["title"]="tampered";if err:=h.st.SaveApproval(a);err!=nil{t.Fatal(err)}
 case "expiry":a.ExpiresAt=time.Now().Add(-time.Second);a.RequestDigest=a.Binding();if err:=h.st.SaveApproval(a);err!=nil{t.Fatal(err)}
 case "grant":if w:=h.call("/v1/apps/a/deny/repo.github.create_issue","{}","admin");w.Code!=200{t.Fatal("deny failed")}
 case "connection":if _,err:=h.broker.Rotate(context.Background(),"github:work","new-fixture",nil);err!=nil{t.Fatal(err)}
 case "policy":if w:=h.call("/v1/apps/a/policy",`[{"effect":"approval","operation":"repo.github.create_issue"}]`,"admin");w.Code!=200{t.Fatal("policy replacement failed")}
 case "build":h.s.approvalBuild="different-executable-build"
 case "old-unbound":a.RequestDigest="";a.ExpiresAt=time.Time{};if err:=h.st.SaveApproval(a);err!=nil{t.Fatal(err)}
 }
 if w:=h.decide(p.ApprovalID,"approve","","admin");w.Code!=409{t.Fatalf("stale approval accepted %d %s",w.Code,w.Body.String())}
 if h.calls.Load()!=0{t.Fatal("stale approval dispatched")}
 if w:=h.decide(p.ApprovalID,"approve","","admin");w.Code!=409{t.Fatal("terminal approval reopened")}
 })}
}
func TestF05T04ConcurrentApprovers(t *testing.T){
 for _,sqlite:=range []bool{false,true}{t.Run(map[bool]string{true:"sqlite",false:"file"}[sqlite],func(t *testing.T){
 h:=f05Setup(t,sqlite);p:=h.pending(t,"same")
 var wg sync.WaitGroup;var wins atomic.Int32
 for i:=0;i<32;i++{wg.Add(1);go func(){defer wg.Done();w:=h.decide(p.ApprovalID,"approve","","admin");if w.Code==200{wins.Add(1)}else if w.Code!=409{t.Errorf("unexpected status %d",w.Code)}}()};wg.Wait()
 if wins.Load()!=1||h.calls.Load()!=1{t.Fatalf("wins=%d calls=%d",wins.Load(),h.calls.Load())}
 rec,ok:=h.st.GetReceipt(p.ReceiptID);if !ok||rec.ExecutionStatus!=model.ExecCompleted||rec.ApprovalID!=p.ApprovalID{t.Fatal("final receipt binding lost")}
 })}
}
func TestF05T05RepositoryAndChannelRestrictions(t *testing.T){
 h:=f05Setup(t,true)
 rules:=`[{"effect":"approval","operation":"repo.github.create_issue","connection":"github:work","environment":"local","resources":{"repository":"example/checkout"}},{"effect":"allow","operation":"repo.github.comment_issue","resources":{"repository":"example/checkout"}},{"effect":"approval","operation":"chat.slack.post_message","resources":{"channel":"C123"}},{"effect":"deny","operation":"chat.slack.post_message","resources":{"channel":"C999"}}]`
 if w:=h.call("/v1/apps/a/policy",rules,"admin");w.Code!=200{t.Fatalf("valid policy rejected %s",w.Body.String())}
 for i,repo:=range []string{"other","checkout%2f..","checkout/../other","checkout.git","..","checkout?x=1","checkout#x","checkout\\other"}{h.run(t,"repo.github.create_issue","github:work",string(rune('a'+i)),map[string]any{"owner":"example","repo":repo,"title":"fixture"},403)}
 for i,channel:=range []string{"C999","#C123","%43%31%32%33","c123","C123 ","@alice"}{h.run(t,"chat.slack.post_message","slack:work","slack"+string(rune('a'+i)),map[string]any{"channel":channel,"text":"fixture"},403)}
 h.run(t,"repo.github.comment_issue","github:work","issue-path",map[string]any{"owner":"example","repo":"checkout","issue_number":"1/../../other","body":"fixture"},403)
 if h.calls.Load()!=0{t.Fatal("denied resource dispatched")}
 p:=h.pending(t,"valid-repo");if w:=h.decide(p.ApprovalID,"approve","","admin");w.Code!=200{t.Fatalf("canonical repository denied: %s",w.Body.String())}
 q:=h.run(t,"chat.slack.post_message","slack:work","valid-channel",map[string]any{"channel":"C123","text":"fixture"},202);if w:=h.decide(q.ApprovalID,"approve","","admin");w.Code!=200{t.Fatal("channel denied")}
 // A broad allow cannot undo a specific explicit deny.
 if w:=h.call("/v1/apps/a/policy",`[{"effect":"allow","operation":"repo.github.create_issue"},{"effect":"deny","operation":"repo.github.create_issue","resources":{"repository":"example/checkout"}}]`,"admin");w.Code!=200{t.Fatal("deny rules rejected")}
 h.run(t,"repo.github.create_issue","github:work","deny-wins",map[string]any{"owner":"EXAMPLE","repo":"CHECKOUT","title":"fixture"},403)
 if h.calls.Load()!=2{t.Fatal("resource check did not constrain dispatch")}
}

func TestF05DispatchRevalidatesCurrentPolicy(t *testing.T){
 h:=f05Setup(t,true)
 req:=model.ExecutionRequest{Operation:"repo.github.search_code",Connection:"github:work",Caller:model.Caller{App:"a"},Input:map[string]any{"query":"fixture"}}
 op,ok:=findOp(h.s.reg.Operations(),req.Operation);if !ok{t.Fatal("operation missing")}
 // Pretend a prior evaluation allowed the read. A current explicit deny wins
 // at the dispatch admission boundary, even though the supplied decision allows.
 if w:=h.call("/v1/apps/a/deny/repo.github.search_code","{}","admin");w.Code!=200{t.Fatal("deny failed")}
 res,code:=h.s.dispatch(context.Background(),req,op,model.PolicyDecision{Decision:"allow"},"rec-stale-policy",time.Now(),"none")
 if code!=403||res.ProviderEffect!="not_attempted"||h.calls.Load()!=0{t.Fatalf("stale policy dispatched %+v",res)}
}
