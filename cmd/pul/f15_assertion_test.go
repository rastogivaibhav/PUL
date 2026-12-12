package main

import (
 "encoding/json"
 "testing"

 "github.com/vaibhav/pul/internal/fixtures"
 "github.com/vaibhav/pul/internal/model"
)

func TestF15RuntimeAssertionMismatch(t *testing.T) {
 count:=1
 f:=fixtures.Fixture{RequestDigest:"synthetic-test",Response:fixtures.Response{Count:&count},Status:"success"}
 result:=model.ExecutionResult{Mode:"replay",Status:model.ExecSimulated,ProviderEffect:"none_simulated",Output:f.Output("replay")}
 raw,err:=json.Marshal(result);if err!=nil{t.Fatal(err)}
 out:=fixtureSuiteResult{Mode:"replay",Simulated:true}
 recordFixtureAssertion(&out,f,"replay",200,200,raw)
 if out.Passed!=1||out.Failed!=0||fixtureSuiteExit(out)!=0{t.Fatal("correct response failed")}
 // Same successful HTTP/runtime envelope, deliberately wrong observed payload.
 result.Output=map[string]any{"mode":"replay","result":map[string]any{"count":2}}
 raw,err=json.Marshal(result);if err!=nil{t.Fatal(err)}
 out=fixtureSuiteResult{Mode:"replay",Simulated:true}
 recordFixtureAssertion(&out,f,"replay",200,200,raw)
 if out.Passed!=0||out.Failed!=1||fixtureSuiteExit(out)!=5{t.Fatal("runtime assertion mismatch did not fail closed")}
}
