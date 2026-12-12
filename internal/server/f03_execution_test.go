package server

import (
 "context"
 "errors"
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
