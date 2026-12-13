package connector
import(
 "context"
 "testing"
 "github.com/vaibhav/pul/internal/model"
)
func TestF20NativeWinsReviewedCollision(t *testing.T){
 native:=testConnector{provider:"fixture",marker:"native",ops:[]model.Operation{{Name:"api.fixture.getitem",Provider:"fixture",ExecutionMode:"native"}}}
 reviewed:=testConnector{provider:"fixture",marker:"reviewed",ops:[]model.Operation{{Name:"api.fixture.getitem",Provider:"fixture",ExecutionMode:"native",ReviewDigest:model.Digest("review")}}}
 for _,r:=range []*Registry{NewRegistry(native,reviewed),NewRegistry(reviewed,native)}{
  c,ok:=r.ConnectorForOperation("api.fixture.getitem");if !ok{t.Fatal("native operation lost")}
  out,_:=c.Execute(context.Background(),model.ExecutionRequest{});if out["marker"]!="native"{t.Fatal("reviewed pack shadowed native operation")}
  c,ok=r.Connector("fixture");if !ok{t.Fatal("native provider lost")};out,_=c.Execute(context.Background(),model.ExecutionRequest{});if out["marker"]!="native"{t.Fatal("reviewed pack shadowed native provider")}
 }
}
