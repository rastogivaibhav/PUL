package main

import(
 "context"
 "encoding/json"
 "flag"
 "io"
 "net/http"
 "net/url"
 "runtime"
 "github.com/vaibhav/pul/internal/sqlstore"
 "github.com/vaibhav/pul/internal/store"
 "os"
 "strings"
 "time"

 "github.com/vaibhav/pul/internal/model"
)
type doctorCheck struct{ID string `json:"id"`;Status string `json:"status"`;Detail string `json:"detail"`;Remediation string `json:"remediation,omitempty"`}
type doctorReport struct{Checks []doctorCheck `json:"checks"`}
func configCheck()doctorCheck{
 fail:=doctorCheck{"config","fail","invalid local configuration","check PUL_URL, PUL_STORE, SQLite and receipt quota settings"}
 if _,err:=localProbeURL(base());err!=nil{return fail}
 mode:=strings.ToLower(os.Getenv("PUL_STORE"))
 if mode!=""&&mode!="auto"&&mode!="sql"&&mode!="file"{return fail}
 if mode=="file"{if os.Getenv("PUL_DB_DRIVER")!=""||os.Getenv("PUL_DB_DSN")!=""{return fail}}else if path,err:=sqlitePath();err!=nil||path==""||path==":memory:"||strings.HasPrefix(path,"file:"){return fail}
 sm:=os.Getenv("PUL_SECRET_MODE");if sm!=""&&sm!="file"&&sm!="env"{return fail}
 if model.EvidenceLimit()==0{return fail}
 return doctorCheck{"config","pass","local configuration valid",""}
}
func inspectDoctor(ctx context.Context,endpoint,app,connection,appToken,adminToken string)doctorReport{
 report:=doctorReport{Checks:[]doctorCheck{configCheck()}}
 add:=func(id,status,detail,fix string){report.Checks=append(report.Checks,doctorCheck{id,status,detail,fix})}
 if report.Checks[0].Status=="fail"{add("runtime","not_run","invalid configuration","correct configuration first");return report}
 status,raw,err:=requestLocal(ctx,endpoint,"GET","/ready",nil,nil,5*time.Second)
 if err!=nil{add("runtime","fail","local runtime unavailable","run pul init and pul start; inspect startup error");report.Checks=append(report.Checks,offlineStoreCheck(ctx));return report}
 add("runtime","pass","local runtime reachable","")
 var ready map[string]string
 if status!=200||json.Unmarshal(raw,&ready)!=nil||ready["status"]!="ready"{add("store","fail","runtime not ready; store or evidence configuration unavailable","inspect local DB and receipt quota");return report}
 add("store","pass","local store readiness confirmed","")
 if connection==""{add("connection","not_run","no named connection selected","use --app and --connection");add("provider","not_run","no external calls by default","use pul probe for an authorized read");return report}
 q:=url.Values{"connection":{connection}}
 auth:=func(r *http.Request){if app!=""{r.Header.Set("Authorization","Bearer "+appToken);r.Header.Set("X-PUL-App",app)}else{r.Header.Set("X-PUL-Admin-Token",adminToken)}}
 if app!=""{q.Set("app",app)}
 if app!=""&&appToken==""||app==""&&adminToken==""{add("connection","fail","application or operator credential missing","supply protected credential");return report}
 status,raw,err=requestLocal(ctx,endpoint,"GET","/v1/doctor?"+q.Encode(),nil,auth,5*time.Second)
 var remote doctorReport
 if err!=nil||status!=200||json.Unmarshal(raw,&remote)!=nil{add("connection","fail","connection check unavailable or unauthorized","verify credential and local runtime");return report}
 for _,check:=range remote.Checks{if check.ID=="connection"||check.ID=="provider"{report.Checks=append(report.Checks,check)}}
 return report
}
func doctorCmd(args []string){
 fs:=flag.NewFlagSet("doctor",flag.ContinueOnError);fs.SetOutput(io.Discard)
 asJSON:=fs.Bool("json",false,"machine-readable JSON");app:=fs.String("app","","application");conn:=fs.String("connection","","named connection")
 if fs.Parse(args)!=nil||fs.NArg()!=0||*app!=""&&!safeAppID(*app){cliFailure("invalid doctor arguments",2)}
 _=asJSON // default is also JSON for script-friendly output
 report:=inspectDoctor(context.Background(),base(),*app,*conn,os.Getenv("PUL_APP_TOKEN"),os.Getenv("PUL_ADMIN_TOKEN"))
 json.NewEncoder(os.Stdout).Encode(report)
 for _,c:=range report.Checks{if c.Status=="fail"{os.Exit(7)}}
}

// Read-only offline inspection: never create a store, migrate a DB or recover
// an in-progress execution simply because doctor was invoked.
func offlineStoreCheck(ctx context.Context)doctorCheck{
 fail:=doctorCheck{"store","fail","local store unreadable or invalid","inspect configured database; restore verified backup if needed"}
 missing:=doctorCheck{"store","warn","local store not initialized","run pul init"}
 if strings.EqualFold(os.Getenv("PUL_STORE"),"file"){
  path:=dataPath();info,err:=os.Lstat(path);if os.IsNotExist(err){return missing}
  if err!=nil||!info.Mode().IsRegular()||runtime.GOOS!="windows"&&info.Mode().Perm()&0077!=0||info.Size()>64<<20{return fail}
  file,err:=os.Open(path);if err!=nil{return fail};defer file.Close()
  raw,err:=io.ReadAll(io.LimitReader(file,(64<<20)+1));var st store.State
  if err!=nil||len(raw)>64<<20||json.Unmarshal(raw,&st)!=nil||st.Apps==nil||st.Receipts==nil||st.Approvals==nil||st.Idempotency==nil{return fail}
 }else{
  path,err:=sqlitePath();if err!=nil{return fail}
  if _,err=os.Lstat(path);os.IsNotExist(err){return missing}else if err!=nil{return fail}
  check,cancel:=context.WithTimeout(ctx,3*time.Second);defer cancel()
  if err:=sqlstore.CheckLocalReadOnly(check,path);err!=nil{return fail}
 }
 return doctorCheck{"store","pass","local store passes read-only offline inspection",""}
}
