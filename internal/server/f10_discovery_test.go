package server
import("encoding/json";"net/http/httptest";"path/filepath";"strings";"testing";"github.com/vaibhav/pul/connectors/github";"github.com/vaibhav/pul/connectors/slack";"github.com/vaibhav/pul/internal/connector";"github.com/vaibhav/pul/internal/model";"github.com/vaibhav/pul/internal/pack";"github.com/vaibhav/pul/internal/store")
func TestF10T01ScopeConditionalDenyCatalogAndVersion(t *testing.T){
 t.Setenv("PUL_ADMIN_TOKEN","fixture-admin");t.Setenv("PUL_ALLOW_LEGACY_TOKENLESS","")
 st,err:=store.New(filepath.Join(t.TempDir(),"db.json"));if err!=nil{t.Fatal(err)}
 rules:=[]model.PolicyRule{{Effect:"approval",Operation:"repo.github.create_issue",Connection:"github:private",Resources:map[string]string{"repository":"private/team"}},{Effect:"allow",Operation:"repo.github.search_code"},{Effect:"deny",Operation:"repo.github.search_code"}}
 if err=st.UpsertApp(model.App{ID:"a",Status:"active",Environment:"local",TokenHash:model.HashToken("fixture-app"),PolicyRules:rules});err!=nil{t.Fatal(err)}
 cat:=pack.NewConnector(pack.Manifest{Provider:"catalogfixture",Operations:[]pack.OperationSpec{{Operation:model.Operation{Name:"api.catalogfixture.hidden",Provider:"catalogfixture"}}}})
 h:=New(st,connector.NewRegistry(github.New(),slack.New(),cat)).Handler()
 call:=func(path,role string)*httptest.ResponseRecorder{req:=httptest.NewRequest("GET",path,nil);if role=="app"{req.Header.Set("X-PUL-App","a");req.Header.Set("Authorization","Bearer fixture-app")};if role=="admin"{req.Header.Set("X-PUL-Admin-Token","fixture-admin")};w:=httptest.NewRecorder();h.ServeHTTP(w,req);return w}
 for _,path:=range []string{"/v1/operations","/v1/search?q=issue","/mcp/tools","/v1/connectors"}{
  if w:=call(path,"");w.Code!=401{t.Fatal("anonymous discovery accepted")}
  w:=call(path,"app");if w.Code!=200{t.Fatal("scoped discovery failed")};raw:=w.Body.String()
  for _,bad:=range []string{"search_code","comment_issue","chat.slack","chat_slack","catalogfixture","private/team","github:private"}{if strings.Contains(raw,bad){t.Fatal("ungranted operation or sensitive constraint exposed")}}
 }
 for _,path:=range []string{"/v1/operations/repo.github.search_code","/v1/describe/chat.slack.post_message","/v1/snippet/repo.github.search_code?language=go","/v1/describe/repo.github.create_issue?version=unknown"}{if w:=call(path,"app");w.Code!=404{t.Fatal("ungranted or version-mismatch metadata visible")}}
 w:=call("/v1/describe/repo.github.create_issue","app");if w.Code!=200||!strings.Contains(w.Body.String(),"named_connection"){t.Fatal("conditional grant hidden")}
 w=call("/v1/snippet/repo.github.create_issue?language=python","app");if w.Code!=200||strings.Contains(w.Body.String(),"private/team")||strings.Contains(w.Body.String(),"fixture-app"){t.Fatal("snippet leaked constraint or credential")}
 if w=call("/v1/catalog","app");w.Code!=401{t.Fatal("catalogue app browsing accepted")}
 if w=call("/v1/catalog","admin");w.Code!=200||!strings.Contains(w.Body.String(),"catalogfixture"){t.Fatal("explicit operator catalog browsing failed")}
 if w=call("/v1/search","admin");strings.Contains(w.Body.String(),"catalogfixture"){t.Fatal("catalogue leaked into executable search")}
 if w=call("/v1/search?connection=github:private","app");w.Code!=200{t.Fatal("connection scope failed")}else{var result struct{Operations []model.Operation};json.Unmarshal(w.Body.Bytes(),&result);if len(result.Operations)!=0{t.Fatal("unbound connection advertised")}}
}
