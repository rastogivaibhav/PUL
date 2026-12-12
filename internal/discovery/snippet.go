package discovery

import (
 "encoding/json"
 "fmt"
 "strings"

 "github.com/vaibhav/pul/internal/model"
)
type Snippet struct{Language string `json:"language"`;Code string `json:"code"`;Prerequisites []string `json:"prerequisites"`;Protocol string `json:"protocol"`}
func Generate(op model.Operation,language string)(Snippet,error){
 example,ok:=Example(op);if !ok{return Snippet{},fmt.Errorf("no reviewed example")}
 requirement:=ConnectionRequirement(op)
 if requirement=="blocked_named_write_adapter_missing"||requirement=="operator_review_required"{return Snippet{},fmt.Errorf("no supported runtime execution path")}
 req:=model.ExecutionRequest{Operation:op.Name,OperationVersion:op.Version,Mode:"live",Caller:model.Caller{App:"app_example"},Input:example}
 if requirement=="named_connection"{req.Connection=op.Provider+":example"}
 if op.Risk!=model.RiskRead{req.IdempotencyKey="replace-with-unique-request-key"}
 raw,_:=json.Marshal(req)
 body:=string(raw)
 out:=Snippet{Language:language,Protocol:"pul-rest-v1",Prerequisites:[]string{"Replace example app, connection and resource values; use only authorized disposable resources.","Set PUL_APP_TOKEN from a protected credential source, never an operator token.","Local PUL runtime at 127.0.0.1:8080. Do not auto-retry writes.","Handle approval_required before dispatch; uncertain outcomes require reconciliation.",requirement}}
 switch language{
 case "curl":
  out.Code="printf 'header = \"Authorization: Bearer %s\"\\n' \"$PUL_APP_TOKEN\" | curl --config - --noproxy '*' --max-time 90 -sS --fail-with-body -H 'Content-Type: application/json' --data-binary '"+strings.ReplaceAll(body,"'","'\\''")+"' http://127.0.0.1:8080/v1/execute\n"
 case "python":
  quoted,_:=json.Marshal(body)
  out.Code="import json, os, urllib.request\nclass NoRedirect(urllib.request.HTTPRedirectHandler):\n    def redirect_request(self, *args, **kwargs):\n        return None\nbody = "+string(quoted)+".encode()\nrequest = urllib.request.Request('http://127.0.0.1:8080/v1/execute', data=body, headers={'Authorization': 'Bearer ' + os.environ['PUL_APP_TOKEN'], 'Content-Type': 'application/json'})\nopener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())\nwith opener.open(request, timeout=90) as response:\n    result = json.loads(response.read(4194305))\n    print(result['status'])\n"
 case "typescript":
  out.Code="const response = await fetch('http://127.0.0.1:8080/v1/execute', {method:'POST', redirect:'error', signal:AbortSignal.timeout(90000), headers:{'Authorization':'Bearer '+process.env.PUL_APP_TOKEN,'Content-Type':'application/json'}, body:JSON.stringify("+body+")});\nconst result = await response.json();\nconsole.log(result.status);\nexport {};\n"
 case "go":
  quoted,_:=json.Marshal(body)
  out.Code="package main\nimport (\"bytes\";\"encoding/json\";\"fmt\";\"net/http\";\"os\";\"time\";\"io\")\nfunc main(){\n client:=&http.Client{Timeout:90*time.Second,Transport:&http.Transport{},CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}\n req,err:=http.NewRequest(\"POST\",\"http://127.0.0.1:8080/v1/execute\",bytes.NewReader([]byte("+string(quoted)+")));if err!=nil{panic(\"invalid request\")}\n req.Header.Set(\"Authorization\",\"Bearer \"+os.Getenv(\"PUL_APP_TOKEN\"));req.Header.Set(\"Content-Type\",\"application/json\")\n response,err:=client.Do(req);if err!=nil{panic(\"outcome unavailable; reconcile before retry\")};defer response.Body.Close()\n var result struct{Status string `json:\"status\"`};if json.NewDecoder(io.LimitReader(response.Body,4194304)).Decode(&result)!=nil{panic(\"invalid result\")};fmt.Println(result.Status)\n}\n"
 case "mcp":
  // F12 owns standards-compliant MCP. This is explicitly the legacy HTTP adapter.
  payload:=map[string]any{"tool":strings.ReplaceAll(op.Name,".","_"),"caller":req.Caller,"input":req.Input,"mode":req.Mode,"operationVersion":req.OperationVersion}
  if req.Connection!=""{payload["connection"]=req.Connection};if req.IdempotencyKey!=""{payload["idempotencyKey"]=req.IdempotencyKey}
  b,_:=json.MarshalIndent(payload,"","  ");out.Code=string(b)+"\n";out.Protocol="legacy-pul-http-mcp-bridge";out.Prerequisites=append(out.Prerequisites,"POST JSON to /mcp/call with application bearer token. Not standard MCP; F12 pending.")
 default:return Snippet{},fmt.Errorf("unsupported snippet language")
 };return out,nil
}
