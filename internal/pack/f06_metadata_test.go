package pack
import("context";"testing";"github.com/vaibhav/pul/internal/model")
func TestF06T01ManifestCannotSelfCertify(t *testing.T){
 p:=NewConnector(Manifest{Provider:"fixture",Version:"1",Maturity:MaturityProductionCertified,Operations:[]OperationSpec{{Operation:model.Operation{Name:"api.fixture.read",Provider:"fixture",Maturity:MaturityProductionCertified,ExecutionMode:"native"},Maturity:MaturityProductionCertified,Protocol:"rest",Rest:&RestSpec{Method:"GET",ServerURL:"https://example.com",Path:"/"}}}})
 op:=p.Operations()[0];if op.ExecutionMode!="catalog_only"||op.Maturity!=MaturityCatalogImported{t.Fatal("unreviewed manifest self-certified")}
 if out,err:=p.Execute(context.Background(),model.ExecutionRequest{Operation:op.Name});err!=nil||out["mode"]!="catalog_only"{t.Fatal("metadata mode not identified")}
 if _,err:=p.Execute(context.Background(),model.ExecutionRequest{Operation:op.Name,Mode:"live"});err==nil{t.Fatal("live request allowed")}
}
