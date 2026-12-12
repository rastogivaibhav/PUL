package connector
import("context";"testing";"github.com/vaibhav/pul/internal/model")
func TestF06T04NativeWinsEvenIfCatalogueRegisteredFirst(t *testing.T){
 native:=testConnector{provider:"github",marker:"native",ops:[]model.Operation{{Name:"repo.github.search_code",Provider:"github"}}}
 pack:=testConnector{provider:"github",marker:"pack",ops:[]model.Operation{{Name:"repo.github.search_code",Provider:"github",ExecutionMode:"catalog_only"}}}
 for _,list:=range [][]Connector{{native,pack},{pack,native}}{
  reg:=NewRegistry(list...);c,_:=reg.ConnectorForOperation("repo.github.search_code");out,_:=c.Execute(context.Background(),model.ExecutionRequest{})
  provider,_:=reg.Connector("github");p,_:=provider.Execute(context.Background(),model.ExecutionRequest{})
  if out["marker"]!="native"||p["marker"]!="native"||len(reg.Collisions())!=1{t.Fatal("native precedence or collision reporting failed")}
 }
}
func TestF06InputContractAndMetadata(t *testing.T){
 op:=Describe(model.Operation{Name:"repo.github.search_code",Provider:"github",Risk:model.RiskRead})
 if op.InputSchema==nil||op.Version==""||op.Retry!="safe_read"||len(op.AllowedHosts)!=1{t.Fatal("missing descriptor")}
 for _,in:=range []map[string]any{{},{"query":5},{"query":""},{"query":"fixture","headers":map[string]any{}},{"query":"fixture","url":"https://other.example.com"}}{if ValidateInput(op,in)==nil{t.Fatal("invalid input accepted")}}
 if err:=ValidateInput(op,map[string]any{"query":"fixture"});err!=nil{t.Fatal(err)}
 draft:=model.Operation{Name:"email.gmail.draft"};if ValidateInput(draft,map[string]any{"to":"a@example.com\r\nBcc: b@example.com","subject":"fixture","body":"fixture"})==nil{t.Fatal("MIME injection accepted")}
}
