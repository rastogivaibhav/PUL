package rest
import("testing")
func TestF06T02MalformedAndUnapprovedOrigins(t *testing.T){
 t.Setenv("PUL_REST_ALLOWLIST","example.com,127.0.0.1,*.example.org")
 t.Setenv("PUL_REST_ALLOW_HTTP","true")
 for _,u:=range []string{"http://example.com","https://alice:secret@example.com","https://example.com:444","https://127.0.0.1","https://example.com./","https://sub.example.org","https://example.com/#fragment"}{
  if err:=New().allowed(u);err==nil{t.Errorf("unsafe origin accepted: %s",u)}
 }
 if err:=New().allowed("https://example.com/path");err!=nil{t.Fatal(err)}
}
