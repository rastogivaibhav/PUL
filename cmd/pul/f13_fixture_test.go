package main
import("encoding/json";"testing";"github.com/vaibhav/pul/internal/model";"github.com/vaibhav/pul/internal/fixtures")
func TestF13OfflineSuiteUsesIsolatedStore(t *testing.T){
 reg:=offlineRegistry();var op model.Operation;for _,v:=range reg.Operations(){if v.Name=="repo.github.search_code"{op=v}}
 in:=map[string]any{"query":"fixture"};count:=1
 f:=fixtures.Fixture{Version:1,App:"fixture_app",Namespace:"suite",Operation:op.Name,ConnectorVersion:model.Digest(op),RequestDigest:fixtures.Key(op,"suite",in),Input:in,Response:fixtures.Response{Count:&count},Status:"success",Source:"synthetic",Sanitized:true}
 raw,_:=json.Marshal([]fixtures.Fixture{f});c,err:=fixtures.Parse(raw,reg.Operations());if err!=nil{t.Fatal(err)}
 t.Setenv("PUL_STATE","/nonexistent/production-state");t.Setenv("PUL_SECRETS","/nonexistent/production-vault");t.Setenv("PUL_REQUIRE_LIVE","")
 for _,mode:=range []string{"mock","replay"}{out,err:=runFixtureSuite(c,reg,mode);if err!=nil||out.Passed!=1||out.Failed!=0||!out.Simulated{t.Fatal("offline runner failed")}}
}
