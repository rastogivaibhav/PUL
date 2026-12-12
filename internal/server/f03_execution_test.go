package server

import (
 "context"
 "errors"
 "os"
 "os/exec"
 "path/filepath"
 "sync"
 "sync/atomic"
 "testing"
 "time"

 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/sqlstore"
 "github.com/vaibhav/pul/internal/store"
)

type f03Connector struct{ calls atomic.Int32; timeout bool; entered,release chan struct{} }
func(*f03Connector)Provider()string{return "f03"}
func(*f03Connector)Health(context.Context)error{return nil}
func(*f03Connector)Operations()[]model.Operation{return []model.Operation{{Name:"test.f03.write",Provider:"f03",Risk:model.RiskWrite,ApprovalDefault:model.ApprovalNone}}}
func(c *f03Connector)Execute(ctx context.Context,req model.ExecutionRequest)(map[string]any,error){c.calls.Add(1);if c.entered!=nil{close(c.entered);<-c.release};if c.timeout{return nil,context.DeadlineExceeded};return map[string]any{"fixture":true},nil}

type faultStore struct{StoreAPI; before,after bool}
func(s faultStore)SaveReceipt(r model.Receipt)error{if s.before&&r.ExecutionStatus==model.ExecInProgress||s.after&&r.ExecutionStatus==model.ExecCompleted{return errors.New("injected persistence failure")};return s.StoreAPI.SaveReceipt(r)}

func f03Request()model.ExecutionRequest{return model.ExecutionRequest{Operation:"test.f03.write",Caller:model.Caller{App:"a"},Input:map[string]any{"x":"fixture"},IdempotencyKey:"key"}}
func f03Setup(t *testing.T)(*store.Store,*f03Connector){t.Helper();st,err:=store.New(filepath.Join(t.TempDir(),"state.json"));if err!=nil{t.Fatal(err)};if err=st.UpsertApp(model.App{ID:"a",Status:"active",AllowedOperations:[]string{"test.f03.write"}});err!=nil{t.Fatal(err)};return st,&f03Connector{}}
func TestF03T01FailureBeforeDispatch(t *testing.T){st,c:=f03Setup(t);s:=New(faultStore{StoreAPI:st,before:true},connector.NewRegistry(c));res,_:=s.executeWithIdempotency(context.Background(),f03Request(),time.Now());if c.calls.Load()!=0||res.ProviderEffect!="not_attempted"||res.Status==model.ExecCompleted{t.Fatalf("unsafe result %+v",res)}}
func TestF03T02FailureAfterSuccess(t *testing.T){st,c:=f03Setup(t);s:=New(faultStore{StoreAPI:st,after:true},connector.NewRegistry(c));res,_:=s.executeWithIdempotency(context.Background(),f03Request(),time.Now());if c.calls.Load()!=1||res.Status!=model.ExecUncertain{t.Fatalf("unsafe result %+v",res)};r,ok:=st.GetReceipt(res.ReceiptID);if !ok||r.ExecutionStatus!=model.ExecInProgress||r.ProviderEffect!="attempted_unknown"{t.Fatal("dispatch intent lost")}}
func TestF03T03RestartNoDuplicate(t *testing.T){
 ctx:=context.Background()
 for _,mode:=range []string{"file","sqlite"}{t.Run(mode,func(t *testing.T){
  path:=filepath.Join(t.TempDir(),"state");var st StoreAPI
  open:=func()StoreAPI{if mode=="file"{s,e:=store.New(path);if e!=nil{t.Fatal(e)};return s};s,e:=sqlstore.Open(ctx,"sqlite",path);if e!=nil{t.Fatal(e)};return s}
  st=open();if e:=st.UpsertApp(model.App{ID:"a",Status:"active",AllowedOperations:[]string{"test.f03.write"}});e!=nil{t.Fatal(e)}
  c:=&f03Connector{};s:=New(faultStore{StoreAPI:st,after:true},connector.NewRegistry(c));first,_:=s.executeWithIdempotency(ctx,f03Request(),time.Now());if first.Status!=model.ExecUncertain{t.Fatal(first)}
  if db,ok:=st.(*sqlstore.Store);ok{db.Close()};st=open();if db,ok:=st.(*sqlstore.Store);ok{defer db.Close();if e:=db.RecoverInterrupted(ctx);e!=nil{t.Fatal(e)}}
  s=New(st,connector.NewRegistry(c));second,_:=s.executeWithIdempotency(ctx,f03Request(),time.Now());if second.Status!=model.ExecUncertain||first.ReceiptID!=second.ReceiptID||c.calls.Load()!=1{t.Fatalf("duplicate or lost result %+v",second)}
 })}
}
func TestF03T04HundredConcurrent(t *testing.T){st,c:=f03Setup(t);c.entered=make(chan struct{});c.release=make(chan struct{});s:=New(st,connector.NewRegistry(c));results:=make(chan model.ExecutionResult,100);var wg sync.WaitGroup
 for i:=0;i<100;i++{wg.Add(1);go func(){defer wg.Done();res,_:=s.executeWithIdempotency(context.Background(),f03Request(),time.Now());results<-res}()};<-c.entered;close(c.release);wg.Wait();close(results);id:="";for res:=range results{if id==""{id=res.ReceiptID};if id==""||id!=res.ReceiptID{t.Fatal("different receipt")}};if c.calls.Load()!=1{t.Fatalf("calls=%d",c.calls.Load())}
}
func TestF03T05FingerprintConflict(t *testing.T){st,c:=f03Setup(t);s:=New(st,connector.NewRegistry(c));s.executeWithIdempotency(context.Background(),f03Request(),time.Now());for _,change:=range []func(*model.ExecutionRequest){func(r *model.ExecutionRequest){r.Connection="github:other"},func(r *model.ExecutionRequest){r.Mode="mock"},func(r *model.ExecutionRequest){r.Input["x"]="different"}}{r:=f03Request();change(&r);_,code:=s.executeWithIdempotency(context.Background(),r,time.Now());if code!=409{t.Fatalf("conflict code %d",code)}};if c.calls.Load()!=1{t.Fatal("conflict dispatched")}}
func TestF03T06TimeoutAfterAcceptance(t *testing.T){st,c:=f03Setup(t);c.timeout=true;s:=New(st,connector.NewRegistry(c));first,_:=s.executeWithIdempotency(context.Background(),f03Request(),time.Now());second,_:=s.executeWithIdempotency(context.Background(),f03Request(),time.Now());if first.Status!=model.ExecUncertain||second.Status!=model.ExecUncertain||first.ReceiptID!=second.ReceiptID||c.calls.Load()!=1{t.Fatal("unsafe retry or outcome")}}

type crashConnector struct{f03Connector; marker string}
func(c *crashConnector)Execute(ctx context.Context,req model.ExecutionRequest)(map[string]any,error){
 f,err:=os.OpenFile(c.marker,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600);if err!=nil{os.Exit(78)}
 if _,err=f.WriteString("fixture side effect");err!=nil{os.Exit(78)}
 if err=f.Sync();err!=nil{os.Exit(78)};if err=f.Close();err!=nil{os.Exit(78)}
 os.Exit(77) // abrupt process termination before connector result or receipt
 return nil,nil
}
func TestF03CrashChild(t *testing.T){
 path:=os.Getenv("PUL_F03_TEST_CRASH_PATH");if path==""{t.Skip("subprocess helper")}
 var st StoreAPI
 if os.Getenv("PUL_F03_TEST_CRASH_MODE")=="sqlite"{db,err:=sqlstore.Open(context.Background(),"sqlite",path);if err!=nil{t.Fatal(err)};st=db}else{db,err:=store.New(path);if err!=nil{t.Fatal(err)};st=db}
 c:=&crashConnector{marker:os.Getenv("PUL_F03_TEST_CRASH_MARKER")}
 New(st,connector.NewRegistry(c)).executeWithIdempotency(context.Background(),f03Request(),time.Now())
 t.Fatal("expected process crash after dispatch")
}
func TestF03T03AbruptProcessCrash(t *testing.T){
 for _,mode:=range []string{"file","sqlite"}{t.Run(mode,func(t *testing.T){
  dir:=t.TempDir();path:=filepath.Join(dir,"state");marker:=filepath.Join(dir,"effect")
  open:=func()StoreAPI{if mode=="sqlite"{db,err:=sqlstore.Open(context.Background(),"sqlite",path);if err!=nil{t.Fatal(err)};return db};db,err:=store.New(path);if err!=nil{t.Fatal(err)};return db}
  st:=open();if err:=st.UpsertApp(model.App{ID:"a",Status:"active",AllowedOperations:[]string{"test.f03.write"}});err!=nil{t.Fatal(err)}
  if db,ok:=st.(*sqlstore.Store);ok{db.Close()}
  cmd:=exec.Command(os.Args[0],"-test.run=^TestF03CrashChild$")
  cmd.Env=append(os.Environ(),"PUL_F03_TEST_CRASH_PATH="+path,"PUL_F03_TEST_CRASH_MODE="+mode,"PUL_F03_TEST_CRASH_MARKER="+marker)
  err:=cmd.Run();exit,ok:=err.(*exec.ExitError);if !ok||exit.ExitCode()!=77{t.Fatalf("expected abrupt exit 77; got %v",err)}
  if raw,err:=os.ReadFile(marker);err!=nil||string(raw)!="fixture side effect"{t.Fatal("fixture side effect not recorded")}
  st=open();if db,ok:=st.(*sqlstore.Store);ok{defer db.Close();if err:=db.RecoverInterrupted(context.Background());err!=nil{t.Fatal(err)}}
  c:=&f03Connector{};s:=New(st,connector.NewRegistry(c));res,_:=s.executeWithIdempotency(context.Background(),f03Request(),time.Now())
  if res.Status!=model.ExecUncertain||res.ProviderEffect!="attempted_unknown"||c.calls.Load()!=0{t.Fatalf("unsafe crash replay %+v calls=%d",res,c.calls.Load())}
 })}
}
