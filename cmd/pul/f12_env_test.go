package main
import "testing"
func TestF12EnvironmentRejectsAmbientCredentials(t *testing.T){
 if !cleanMCPEnvironment([]string{"HOME=/home/user","SystemRoot=C:\\Windows"}){t.Fatal("clean environment rejected")}
 for _,key:=range []string{"PUL_ADMIN_TOKEN","PUL_ADMIN_TOKEN_FILE","PUL_CONNECTOR_GITHUB_TOKEN","GITHUB_TOKEN","AWS_SECRET_ACCESS_KEY","OPENAI_API_KEY","password","GOOGLE_APPLICATION_CREDENTIALS"}{if cleanMCPEnvironment([]string{key+"=fixture"}){t.Fatal("credential environment accepted")}}
}
