package server

import(
 "errors"
 "net/http"
 "time"
 "github.com/vaibhav/pul/internal/connections"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/project"
)
type configRequest struct{
 YAML string `json:"yaml"`
 App string `json:"app"`
 Profile string `json:"profile"`
 Bindings map[string]string `json:"bindings"`
 ExpectedRevision *uint64 `json:"expectedRevision,omitempty"`
 PlanDigest string `json:"planDigest,omitempty"`
 Confirm bool `json:"confirm,omitempty"`
}
type configStore interface{
 ApplyConfig(model.ConfigChange)(model.App,error)
 ConfigHistory(string)([]model.ConfigEvent,error)
}
func(s *Server) configAdmin(w http.ResponseWriter,r *http.Request)bool{
 w.Header().Set("Cache-Control","no-store");if ok,_:=s.authorizeAdmin(r);!ok{write(w,401,map[string]string{"error":"operator authorization required"});return false};return true
}
func(s *Server) validateConfig(w http.ResponseWriter,r *http.Request){
 if !s.configAdmin(w,r){return}
 var in configRequest;if !decodeRequest(w,r,&in){return};p,err:=project.Parse([]byte(in.YAML))
 if err!=nil||project.Validate(p,s.reg.Operations())!=nil{write(w,400,map[string]string{"error":"invalid project definition"});return}
 write(w,200,map[string]any{"valid":true,"version":1})
}
func(s *Server) configPlan(in configRequest)(project.Plan,model.App,error){
 p,err:=project.Parse([]byte(in.YAML));if err!=nil{return project.Plan{},model.App{},err}
 app,ok:=s.st.GetApp(in.App);if !ok{return project.Plan{},model.App{},errors.New("application unavailable")}
 var rows []connections.Connection
 if len(p.Connections)>0{if s.connections==nil{return project.Plan{},app,errors.New("named broker unavailable")};rows,err=s.connections.List();if err!=nil{return project.Plan{},app,err}}
 plan,err:=project.MakePlan(p,app,in.Profile,in.Bindings,s.reg.Operations(),rows,time.Now());return plan,app,err
}
func(s *Server) planConfig(w http.ResponseWriter,r *http.Request){
 if !s.configAdmin(w,r){return}
 var in configRequest;if !decodeRequest(w,r,&in){return}
 s.appMutation.Lock();defer s.appMutation.Unlock()
 plan,_,err:=s.configPlan(in);if err!=nil{write(w,400,map[string]string{"error":"project or explicit local binding invalid"});return};write(w,200,plan)
}
func(s *Server) applyConfig(w http.ResponseWriter,r *http.Request){
 if !s.configAdmin(w,r){return}
 var in configRequest;if !decodeRequest(w,r,&in){return}
 if !in.Confirm||in.ExpectedRevision==nil||in.PlanDigest==""{write(w,400,map[string]string{"error":"explicit confirmation, reviewed plan digest and expected revision required"});return}
 s.appMutation.Lock();defer s.appMutation.Unlock()
 plan,app,err:=s.configPlan(in)
 if err!=nil||plan.BaseRevision!=*in.ExpectedRevision||plan.Digest!=in.PlanDigest{write(w,409,map[string]string{"error":"stale or invalid plan; re-plan before apply"});return}
 st,ok:=s.st.(configStore);if !ok{write(w,503,map[string]string{"error":"transactional config store unavailable"});return}
 next,err:=st.ApplyConfig(model.ConfigChange{AppID:app.ID,ExpectedRevision:plan.BaseRevision,ExpectedStateDigest:model.Digest(app),Project:plan.Project,Profile:plan.Profile,PlanDigest:plan.Digest,Rules:plan.AfterRules,Locks:plan.ConnectorLocks})
 if errors.Is(err,model.ErrStaleConfig){write(w,409,map[string]string{"error":"stale plan"});return};if err!=nil{write(w,500,map[string]string{"error":"configuration transaction failed"});return}
 write(w,200,map[string]any{"appId":next.ID,"revision":next.PolicyRevision,"digest":plan.Digest})
}
func(s *Server) exportConfig(w http.ResponseWriter,r *http.Request){
 if !s.configAdmin(w,r){return}
 app,ok:=s.st.GetApp(r.URL.Query().Get("app"));if !ok{write(w,404,map[string]string{"error":"app unavailable"});return}
 p,err:=project.Export(app);if err!=nil{write(w,409,map[string]string{"error":"policy cannot be faithfully exported"});return}
 if err=project.Validate(p,s.reg.Operations());err!=nil{write(w,409,map[string]string{"error":"policy cannot be faithfully exported"});return}
 for _,rule:=range app.PolicyRules{op,ok:=findOp(s.reg.Operations(),rule.Operation);if !ok||app.ConnectorLocks[rule.Operation]!=model.Digest(op){write(w,409,map[string]string{"error":"connector locks stale; re-plan before export"});return}}
 raw,err:=project.Marshal(p);if err!=nil{write(w,500,map[string]string{"error":"export failed"});return}
 w.Header().Set("Content-Type","application/yaml");w.WriteHeader(200);w.Write(raw)
}
func(s *Server) configEvents(w http.ResponseWriter,r *http.Request){
 if !s.configAdmin(w,r){return}
 st,ok:=s.st.(configStore);if !ok{write(w,503,map[string]string{"error":"config history unavailable"});return}
 events,err:=st.ConfigHistory(r.URL.Query().Get("app"));if err!=nil||len(events)>1000{write(w,503,map[string]string{"error":"config history unavailable or exceeds limit"});return};write(w,200,events)
}
