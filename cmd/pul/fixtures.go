package main

import (
 "context"
 "encoding/json"
 "errors"
 "flag"
 "io"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strings"

 "github.com/vaibhav/pul/connectors/github"
 "github.com/vaibhav/pul/connectors/gmail"
 "github.com/vaibhav/pul/connectors/jira"
 "github.com/vaibhav/pul/connectors/publicdata"
 "github.com/vaibhav/pul/connectors/rest"
 "github.com/vaibhav/pul/connectors/servicenow"
 "github.com/vaibhav/pul/connectors/slack"
 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/fixtures"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/server"
 "github.com/vaibhav/pul/internal/store"
)
type offlineDescriptor struct{provider string;ops []model.Operation}
func(d offlineDescriptor)Provider()string{return d.provider}
func(d offlineDescriptor)Operations()[]model.Operation{return d.ops}
func(d offlineDescriptor)Health(context.Context)error{return errors.New("offline descriptor")}
func(d offlineDescriptor)Execute(context.Context,model.ExecutionRequest)(map[string]any,error){panic("offline test must never invoke connector")}
func offlineRegistry()*connector.Registry{
 // Construct descriptors with nil secret stores, then discard the actual
 // connectors. No provider credentials, networking, or runtime state loaded.
 native:=connector.NewRegistry(github.New(nil),gmail.New(nil),jira.New(nil),publicdata.New("ons",nil),publicdata.New("environment_agency",nil),publicdata.New("companies_house",nil),rest.New(nil),servicenow.New(nil),slack.New(nil))
 groups:=map[string][]model.Operation{};for _,op:=range native.Operations(){groups[op.Provider]=append(groups[op.Provider],op)}
 r:=connector.NewRegistry();for provider,ops:=range groups{r.Register(offlineDescriptor{provider,ops})};return r
}
func fixtureCmd(command string,args []string){
 reg:=offlineRegistry()
 if command=="fixture"{
  if len(args)==2&&args[0]=="validate"{c,err:=fixtures.Load(args[1],reg.Operations());if err!=nil{cliFailure("invalid fixture catalogue",2)};json.NewEncoder(os.Stdout).Encode(map[string]any{"valid":true,"fixtures":len(c.Entries()),"source":"synthetic"});return}
  if len(args)<2||args[0]!="key"{cliFailure("usage: pul fixture validate <file> or fixture key <operation> --namespace <name> --input <json>",2)}
  fs:=flag.NewFlagSet("fixture key",flag.ContinueOnError);fs.SetOutput(io.Discard)
  namespace:=fs.String("namespace","","fixture namespace");input:=fs.String("input","{}","synthetic JSON input")
  if fs.Parse(args[2:])!=nil||fs.NArg()!=0||!fixtures.ValidNamespace(*namespace)||len(*input)>1<<20{cliFailure("invalid fixture key arguments",2)}
  var value map[string]any;if json.Unmarshal([]byte(*input),&value)!=nil||value==nil{cliFailure("invalid fixture input",2)}
  for _,op:=range reg.Operations(){if op.Name==args[1]&&connector.ValidateInput(op,value)==nil{json.NewEncoder(os.Stdout).Encode(map[string]any{"operation":op.Name,"connectorVersion":model.Digest(op),"requestDigest":fixtures.Key(op,*namespace,value)});return}}
  cliFailure("unknown operation or invalid input",2);return
 }
 fs:=flag.NewFlagSet("test",flag.ContinueOnError);fs.SetOutput(io.Discard)
 mode:=fs.String("mode","","explicit simulation mode");path:=fs.String("fixtures","","catalogue file")
 if fs.Parse(args)!=nil||fs.NArg()!=0||(*mode!="mock"&&*mode!="replay")||*path==""{cliFailure("test requires explicit mode and fixture file",2)}
 c,err:=fixtures.Load(*path,reg.Operations());if err!=nil{cliFailure("invalid fixture catalogue",2)}
 result,err:=runFixtureSuite(c,reg,*mode);if err!=nil{cliFailure("offline fixture suite could not execute",7)}
 json.NewEncoder(os.Stdout).Encode(result);if code:=fixtureSuiteExit(result);code!=0{os.Exit(code)}
}
type fixtureSuiteResult struct{Mode string `json:"mode"`;Passed int `json:"passed"`;Failed int `json:"failed"`;Simulated bool `json:"simulated"`}
func fixtureSuiteExit(result fixtureSuiteResult) int { if result.Failed!=0{return 5};return 0 }
func runFixtureSuite(c *fixtures.Catalog,reg *connector.Registry,mode string)(fixtureSuiteResult,error){
 out:=fixtureSuiteResult{Mode:mode,Simulated:true}
 dir,err:=os.MkdirTemp("","pul-fixture-test-");if err!=nil{return out,err};defer os.RemoveAll(dir)
 st,err:=store.New(filepath.Join(dir,"test.json"));if err!=nil{return out,err}
 entries:=c.Entries();grants:=map[string][]string{};for _,f:=range entries{grants[f.App]=append(grants[f.App],f.Operation)}
 tokens:=map[string]string{}
 for app,ops:=range grants{token:=model.GenerateToken();tokens[app]=token;if err=st.UpsertApp(model.App{ID:app,Status:"active",Environment:"local",AllowedOperations:ops,TokenHash:model.HashToken(token)});err!=nil{return out,err}}
 srv:=server.New(st,reg);srv.EnableFixtures(c);handler:=srv.Handler()
 for _,f:=range entries{
  req:=model.ExecutionRequest{Caller:model.Caller{App:f.App},Operation:f.Operation,Input:f.Input,Mode:mode,FixtureNamespace:f.Namespace}
  body,_:=json.Marshal(req);r:=httptest.NewRequest("POST","/v1/execute",strings.NewReader(string(body)));r.Header.Set("Authorization","Bearer "+tokens[f.App]);r.Header.Set("X-PUL-App",f.App)
  w:=httptest.NewRecorder();handler.ServeHTTP(w,r)
  want:=200;if f.Status=="failure"{want=422}
  recordFixtureAssertion(&out, f, mode, w.Code, want, w.Body.Bytes())
 }
 return out,nil
}

// Compare the actual response against the catalogue, independently of HTTP success.
func recordFixtureAssertion(out *fixtureSuiteResult,f fixtures.Fixture,mode string,code,want int,raw []byte){
 var result model.ExecutionResult
 if json.Unmarshal(raw,&result)==nil&&code==want&&result.Mode==mode&&result.Status==model.ExecSimulated&&result.ProviderEffect=="none_simulated"&&result.ErrorCode==f.ErrorCode&&model.Digest(result.Output)==model.Digest(f.Output(mode)){out.Passed++}else{out.Failed++}
}
