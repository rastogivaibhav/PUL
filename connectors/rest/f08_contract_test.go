package rest
import("testing";"net/http";"github.com/vaibhav/pul/internal/connector";"github.com/vaibhav/pul/internal/contracttest")
func TestF08T01RestContracts(t *testing.T){
 t.Setenv("PUL_REST_ALLOWLIST","api.example.com")
 contracttest.Run(t,func(client *http.Client)connector.Connector{c:=New();c.client=client;return c},[]contracttest.Case{{Operation:"api.rest.get",Method:"GET",Host:"api.example.com",Path:"/fixture",Auth:"",Input:map[string]any{"url":"https://api.example.com/fixture?offset=2"},Query:map[string]string{"offset":"2"},Status:200,Body:"{\"fixture\":true}"},
{Operation:"api.rest.post",Method:"POST",Host:"api.example.com",Path:"/fixture",Auth:"",Input:map[string]any{"url":"https://api.example.com/fixture","body":map[string]any{"value":"fixture"}},Query:nil,Status:201,Body:"{\"fixture\":true}",CheckBody:contracttest.CheckFields(map[string]any{"value":"fixture"})}})
}
