package github
import("testing";"net/http";"github.com/vaibhav/pul/internal/connector";"github.com/vaibhav/pul/internal/contracttest")
func TestF08T01GithubContracts(t *testing.T){
 
 contracttest.Run(t,func(client *http.Client)connector.Connector{c:=NewScoped("fixture-token");c.client=client;c.maxRetries=0;return c},[]contracttest.Case{{Operation:"repo.github.search_code",Method:"GET",Host:"api.github.com",Path:"/search/code",Auth:"Bearer fixture-token",Input:map[string]any{"query":"fixture & code","page":"2"},Query:map[string]string{"q":"fixture & code","per_page":"10","page":"2"},Status:200,Body:"{\"items\":[],\"total_count\":0}"},
{Operation:"repo.github.create_issue",Method:"POST",Host:"api.github.com",Path:"/repos/acme/work/issues",Auth:"Bearer fixture-token",Input:map[string]any{"owner":"acme","repo":"work","title":"fixture","body":"body"},Query:nil,Status:201,Body:"{\"id\":1,\"number\":1}",CheckBody:contracttest.CheckFields(map[string]any{"title":"fixture","body":"body"})},
{Operation:"repo.github.comment_issue",Method:"POST",Host:"api.github.com",Path:"/repos/acme/work/issues/12/comments",Auth:"Bearer fixture-token",Input:map[string]any{"owner":"acme","repo":"work","issue_number":float64(12),"body":"fixture"},Query:nil,Status:201,Body:"{\"id\":2}",CheckBody:contracttest.CheckFields(map[string]any{"body":"fixture"})}})
}
