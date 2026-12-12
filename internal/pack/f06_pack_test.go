package pack
import("context";"net/http";"net/http/httptest";"sync/atomic";"testing";"github.com/vaibhav/pul/internal/model")
func TestF06T01UnreviewedRESTPackNeverDispatches(t *testing.T){
 var calls atomic.Int32
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){calls.Add(1);w.Write([]byte("{}"))}));defer srv.Close()
 m:=Manifest{SchemaVersion:"pul.integration-pack/v1",Provider:"fixture",Maturity:MaturityProductionCertified,Operations:[]OperationSpec{{Operation:model.Operation{Name:"api.fixture.read",Provider:"fixture"},Protocol:"rest",Maturity:MaturityProductionCertified,Rest:&RestSpec{Method:"GET",ServerURL:srv.URL,Path:"/test"}}}}
 p:=NewConnector(m)
 out,err:=p.Execute(context.Background(),model.ExecutionRequest{Operation:"api.fixture.read",Mode:"live"})
 if err==nil&&out["mode"]!="catalog_only"{t.Fatal("unreviewed pack reported live")}
 if calls.Load()!=0{t.Fatal("unreviewed manifest dispatched")}
}
