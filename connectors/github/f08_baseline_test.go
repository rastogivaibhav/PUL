package github
import("context";"testing";"github.com/vaibhav/pul/internal/model")
func TestF08ExplicitLiveMissingCredential(t *testing.T){
 t.Setenv("PUL_CONNECTOR_GITHUB_TOKEN","")
 out,err:=New().Execute(context.Background(),model.ExecutionRequest{Mode:"live",Operation:"repo.github.search_code",Input:map[string]any{"query":"fixture"}})
 if err==nil||out!=nil{t.Fatal("explicit live missing credentials must not return simulation")}
}
