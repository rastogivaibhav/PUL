package server
import("testing";"encoding/json")
func TestF11BaselinePlanIsReadOnly(t *testing.T){
 h:=f05Setup(t,true)
 before,_:=h.st.GetApp("a")
 input:=map[string]any{"yaml":"version: 1\nproject: checkout\nconnections: {github: 'github:work'}\nprofiles: {agent: {allow: [{operation: repo.github.search_code, connection: github}]}}\n","app":"a","profile":"agent","bindings":map[string]string{"github":"github:work"}}
 raw,_:=json.Marshal(input);w:=h.call("/v1/config/plan",string(raw),"admin")
 if w.Code!=200{t.Fatalf("read-only plan endpoint missing: %d",w.Code)}
 after,_:=h.st.GetApp("a");if before.PolicyRevision!=after.PolicyRevision||h.calls.Load()!=0{t.Fatal("plan mutated state or contacted provider")}
}
