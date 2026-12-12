package mcpadapter
import("encoding/json";"strings";"testing")
func TestF12OutputProjection(t *testing.T){
 raw:=map[string]any{"total_count":float64(2),"token":"fixture-provider-secret","items":[]any{map[string]any{"path":"src/main.go","sha":strings.Repeat("a",40),"repository":map[string]any{"full_name":"example/project","id":float64(12),"token":"fixture-provider-secret"},"body":"fixture-private-operator"},map[string]any{"path":"ghp_fixture-secret","sha":"fixture-private-operator"}}}
 out:=projectOutput("repo.github.search_code",raw,"pul_fixture")
 data,_:=json.Marshal(out)
 if !strings.Contains(string(data),"src/main.go")||!strings.Contains(string(data),"example/project")||strings.Contains(string(data),"fixture")||strings.Contains(string(data),"token"){t.Fatal("unsafe or unusable projection")}
 if len(projectOutput("api.rest.get",map[string]any{"body":"fixture-secret"},""))!=0{t.Fatal("raw REST response exposed")}
}
