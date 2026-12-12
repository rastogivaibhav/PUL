package server
import("context";"net/http";"path/filepath";"testing";"time";"github.com/vaibhav/pul/connectors/github";"github.com/vaibhav/pul/internal/connector";"github.com/vaibhav/pul/internal/model";"github.com/vaibhav/pul/internal/store")
func TestF08T05ExplicitLiveMissingCredentialIsNotAttempted(t *testing.T){
 t.Setenv("PUL_CONNECTOR_GITHUB_TOKEN","");st,err:=store.New(filepath.Join(t.TempDir(),"state.json"));if err!=nil{t.Fatal(err)}
 op:="repo.github.search_code";if err:=st.UpsertApp(model.App{ID:"fixture",Status:"active",Environment:"local",AllowedOperations:[]string{op}});err!=nil{t.Fatal(err)}
 s:=New(st,connector.NewRegistry(github.New()));res,code:=s.executeWithIdempotency(context.Background(),model.ExecutionRequest{Operation:op,Mode:"live",Input:map[string]any{"query":"fixture"},Caller:model.Caller{App:"fixture"}},time.Now())
 if code!=http.StatusFailedDependency||res.Status!=model.ExecFailed||res.ProviderEffect!="not_attempted"||res.Output!=nil{t.Fatal("missing credential misclassified")}
}
