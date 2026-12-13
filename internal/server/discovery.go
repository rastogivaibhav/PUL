package server
import (
 "net/http"
 "strconv"
 "strings"
 "time"
 "github.com/vaibhav/pul/internal/federation"

 "github.com/vaibhav/pul/internal/discovery"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/policy"
)
func(s *Server) discoveryScope(w http.ResponseWriter,r *http.Request)([]model.Operation,string,bool){
 w.Header().Set("Cache-Control","no-store")
 app,ok:=s.receiptScope(w,r);if !ok{return nil,"",false}
 ops:=s.reg.Operations();out:=[]model.Operation{}
 if app==""{for _,op:=range ops{if op.ExecutionMode!="catalog_only"{out=append(out,op)}};return out,"operator",true}
 principal,ok:=s.st.GetApp(app);if !ok||principal.Status!="active"{write(w,401,map[string]string{"error":"invalid application"});return nil,"",false}
 connection:=r.URL.Query().Get("connection")
 // Explicit connection selection is metadata-only and app-bound.
 var connectionOps map[string]string
 if connection!=""{
  connectionOps=map[string]string{}
  if federation.IsOutboundConnection(connection){if s.federationExecution&&s.federation!=nil{for _,op:=range ops{if _,_,e:=s.federation.OutboundRoute(app,connection,principal.Environment,op,time.Now());e==nil{connectionOps[op.Name]=op.ReviewDigest}}}}else if s.connections!=nil{rows,err:=s.connections.List();if err!=nil{write(w,503,map[string]string{"error":"connection metadata unavailable"});return nil,"",false};for _,row:=range rows{if row.ID==connection&&row.AppID==app&&row.Environment==principal.Environment&&row.Status=="active"{for _,op:=range row.Operations{connectionOps[op]=row.ReviewDigest}}}}
 }
 for _,op:=range ops{if connectionOps!=nil{digest,ok:=connectionOps[op.Name];if !ok||digest!=op.ReviewDigest{continue}};if discovery.Visible(principal,op,ops,connection){out=append(out,op)}}
 return out,model.Digest([]any{policy.Version(principal),connection}),true
}
func(s *Server) browseCatalog(w http.ResponseWriter,r *http.Request){
 if ok,_:=s.authorizeAdmin(r);!ok{write(w,401,map[string]string{"error":"operator authorization required"});return}
 w.Header().Set("Cache-Control","no-store")
 s.searchPage(w,r,s.reg.Operations(),"operator-catalog")
}
func(s *Server) searchOperations(w http.ResponseWriter,r *http.Request){ops,scope,ok:=s.discoveryScope(w,r);if ok{s.searchPage(w,r,ops,scope)}}
func(s *Server) searchPage(w http.ResponseWriter,r *http.Request,ops []model.Operation,scope string){
 q:=r.URL.Query();limit:=25
 if raw:=q.Get("limit");raw!=""{n,err:=strconv.Atoi(raw);if err!=nil{write(w,400,map[string]string{"error":"invalid limit"});return};limit=n}
 result,err:=discovery.Search(ops,q.Get("q"),q.Get("provider"),q.Get("risk"),scope,q.Get("pageToken"),limit)
 if err!=nil{write(w,400,map[string]string{"error":"invalid search filters or stale page token"});return};write(w,200,result)
}
func(s *Server) discoveryOp(w http.ResponseWriter,r *http.Request,prefix string)(model.Operation,bool){
 ops,_,ok:=s.discoveryScope(w,r);if !ok{return model.Operation{},false}
 name:=strings.TrimPrefix(r.URL.Path,prefix);version:=r.URL.Query().Get("version")
 op,ok:=findOp(ops,name);if !ok||version!=""&&op.Version!=version{write(w,404,map[string]string{"error":"operation not found"});return model.Operation{},false};return op,true
}
func(s *Server) describeOperation(w http.ResponseWriter,r *http.Request){op,ok:=s.discoveryOp(w,r,"/v1/describe/");if ok{write(w,200,discovery.Describe(op))}}
func(s *Server) snippetOperation(w http.ResponseWriter,r *http.Request){
 op,ok:=s.discoveryOp(w,r,"/v1/snippet/");if !ok{return}
 snippet,err:=discovery.Generate(op,r.URL.Query().Get("language"));if err!=nil{write(w,400,map[string]string{"error":"snippet unavailable"});return};write(w,200,snippet)
}
