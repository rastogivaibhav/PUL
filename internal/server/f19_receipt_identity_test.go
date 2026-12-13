package server

import (
 "context"
 "sync"
 "testing"
 "github.com/vaibhav/pul/internal/model"
)

func TestF19ReceiptIdentityFrozenClock(t *testing.T){
 var ids receiptSequence
 const n=512
 results:=make(chan string,n)
 var wg sync.WaitGroup
 for i:=0;i<n;i++{wg.Add(1);go func(){defer wg.Done();results<-ids.next(1700000000000000000)}()}
 wg.Wait();close(results)
 seen:=map[string]bool{}
 for id:=range results{if !executionID.MatchString(id)||seen[id]{t.Fatal("invalid or duplicate receipt ID under frozen clock")};seen[id]=true}
 if id:=ids.next(1699999999999999999);seen[id]||!executionID.MatchString(id){t.Fatal("clock rollback reused a receipt ID")}
}

func TestF19ReservationCollisionCannotOverwrite(t *testing.T){
 for _,mode:=range []string{"sqlite","file"}{t.Run(mode,func(t *testing.T){
  h:=f07Setup(t,mode)
  const id="rec_123"
  const operation="test.evidence.read"
  req:=model.ExecutionRequest{Operation:operation,Caller:model.Caller{App:"a"},Input:map[string]any{"value":"fixture"},IdempotencyKey:"collision-a"}
  hash:=model.RequestFingerprint(req)
  if _,exists,err:=h.st.ReserveIdempotency("a","collision-a",id,operation,hash);err!=nil||exists{t.Fatal("first reservation failed")}
  if _,_,err:=h.st.ReserveIdempotency("b","collision-b",id,operation,"different");err==nil{t.Fatal("duplicate receipt ID admitted")}
  rec,ok:=h.st.GetReceipt(id);if !ok||rec.App!="a"||rec.IdempotencyKey!="collision-a"||rec.InputHash!=hash{t.Fatal("original reservation overwritten")}
  if _,ok:=h.st.ReceiptForIdempotency("b","collision-b");ok{t.Fatal("foreign reservation bound")}
  if _,ok,err:=h.st.ReserveIdempotency("a","collision-a",id,operation,hash);err!=nil||!ok{t.Fatal("legitimate idempotent lookup broken")}
  res,code:=h.s.executeInternal(context.Background(),req,"none",rec.Timestamp,id)
  if code!=200||res.ReceiptID!=id||h.c.calls.Load()!=1{t.Fatal("original reservation cannot complete")}
 })}
}
