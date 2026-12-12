package server

import (
 "context"
 "net"
 "net/http"
 "time"

 "github.com/vaibhav/pul/internal/model"
)
type doctorCheck struct{ID string `json:"id"`;Status string `json:"status"`;Detail string `json:"detail"`;Remediation string `json:"remediation,omitempty"`}
func(s *Server) localStoreCheck(ctx context.Context)doctorCheck{
 ctx,cancel:=context.WithTimeout(ctx,3*time.Second);defer cancel()
 st,ok:=s.st.(interface{Readiness(context.Context)error});if !ok||st.Readiness(ctx)!=nil{return doctorCheck{"store","fail","local store unavailable","inspect local database; restore from verified backup if required"}}
 return doctorCheck{"store","pass","local store readable",""}
}
func(s *Server) ready(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 if s.localStoreCheck(r.Context()).Status!="pass"||model.EvidenceLimit()==0{write(w,503,map[string]string{"status":"not_ready"});return}
 write(w,200,map[string]string{"status":"ready"})
}
func(s *Server) doctor(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 app:=r.URL.Query().Get("app")
 if app!=""{if ok,_:=s.authorizeExecution(r,app);!ok{write(w,401,map[string]string{"error":"application authorization required"});return}}else if ok,_:=s.authorizeAdmin(r);!ok{write(w,401,map[string]string{"error":"operator authorization required"});return}
 checks:=[]doctorCheck{s.localStoreCheck(r.Context())}
 id:=r.URL.Query().Get("connection")
 if id==""{checks=append(checks,doctorCheck{"connection","not_run","no named connection selected","select --connection with --app"})}else if s.connections==nil{checks=append(checks,doctorCheck{"connection","fail","named connection broker unavailable","initialize encrypted local credentials"})}else{
  status:=s.connections.LocalStatus(id,app,time.Now())
  switch status{case "configured":checks=append(checks,doctorCheck{"connection","pass","named credential configured; provider not contacted",""})
  case "expired":checks=append(checks,doctorCheck{"connection","fail","credential expired","reauthenticate or rotate the named credential"})
  case "inactive":checks=append(checks,doctorCheck{"connection","fail","credential inactive","reauthenticate or create a new named connection"})
  default:checks=append(checks,doctorCheck{"connection","fail","connection missing or not authorized","create or select an authorized named connection"})}
 }
 checks=append(checks,doctorCheck{"provider","not_run","no external calls by default","use explicit pul probe read operation with authorized test credentials"})
 write(w,200,map[string]any{"checks":checks})
}
func(s *Server) EnableShutdown(fn func()){s.shutdown=fn}
func(s *Server) stopRuntime(w http.ResponseWriter,r *http.Request){
 if ok,_:=s.authorizeAdmin(r);!ok{write(w,401,map[string]string{"error":"operator authorization required"});return}
 host,_,err:=net.SplitHostPort(r.RemoteAddr);if err!=nil||net.ParseIP(host)==nil||!net.ParseIP(host).IsLoopback()||r.Header.Get("Forwarded")!=""||r.Header.Get("X-Forwarded-For")!=""{write(w,403,map[string]string{"error":"local operator required"});return}
 if s.shutdown==nil{write(w,409,map[string]string{"error":"runtime shutdown unavailable"});return}
 write(w,200,map[string]string{"status":"stopping"});s.shutdown()
}
