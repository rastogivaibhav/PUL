package server
import("net/http/httptest";"strings";"testing")
func TestF10T01BaselineDiscoveryCannotLeakDeniedOperations(t *testing.T){
 h:=f07Setup(t,"file")
 for _,path:=range []string{"/v1/operations","/v1/operations/test.evidence.deny","/mcp/tools"}{
  req:=httptest.NewRequest("GET",path,nil);req.Header.Set("X-PUL-App","a");req.Header.Set("Authorization","Bearer app-a")
  w:=httptest.NewRecorder();h.handler.ServeHTTP(w,req)
  if strings.Contains(w.Body.String(),"test.evidence.deny")||strings.Contains(w.Body.String(),"test_evidence_deny"){t.Error("unauthorized discovery exposed denied operation")}
 }
}
