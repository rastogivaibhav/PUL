package server
import("encoding/json";"testing";"github.com/vaibhav/pul/internal/model")
func TestF13BaselineExplicitReplayFailsClosed(t *testing.T){
 h:=f05Setup(t,true)
 b,_:=json.Marshal(model.ExecutionRequest{Operation:"repo.github.search_code",Connection:"github:work",Caller:model.Caller{App:"a"},Input:map[string]any{"query":"fixture"},Mode:"replay"})
 w:=h.call("/v1/execute",string(b),"app")
 var result model.ExecutionResult
 if json.Unmarshal(w.Body.Bytes(),&result)!=nil||result.Status!=model.ExecFailed||h.calls.Load()!=0{t.Fatal("replay without fixtures must fail before provider dispatch")}
}
