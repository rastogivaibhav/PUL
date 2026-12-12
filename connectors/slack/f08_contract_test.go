package slack
import("testing";"net/http";"github.com/vaibhav/pul/internal/connector";"github.com/vaibhav/pul/internal/contracttest")
func TestF08T01SlackContracts(t *testing.T){
 
 contracttest.Run(t,func(client *http.Client)connector.Connector{c:=NewScoped("fixture-token");c.client=client;return c},[]contracttest.Case{{Operation:"chat.slack.auth_test",Method:"POST",Host:"slack.com",Path:"/api/auth.test",Auth:"Bearer fixture-token",Input:map[string]any{},Query:nil,Status:200,Body:"{\"ok\":true,\"team_id\":\"T123\",\"user_id\":\"U123\"}",CheckBody:contracttest.CheckFields(map[string]any{})},
{Operation:"chat.slack.post_message",Method:"POST",Host:"slack.com",Path:"/api/chat.postMessage",Auth:"Bearer fixture-token",Input:map[string]any{"channel":"C123","text":"fixture"},Query:nil,Status:200,Body:"{\"ok\":true,\"ts\":\"1.0\"}",CheckBody:contracttest.CheckFields(map[string]any{"channel":"C123","text":"fixture"})},
{Operation:"chat.slack.create_channel",Method:"POST",Host:"slack.com",Path:"/api/conversations.create",Auth:"Bearer fixture-token",Input:map[string]any{"name":"fixture"},Query:nil,Status:200,Body:"{\"ok\":true,\"channel\":{\"id\":\"C123\"}}",CheckBody:contracttest.CheckFields(map[string]any{"name":"fixture"})}})
}
