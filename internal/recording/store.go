package recording

import (
 "crypto/hmac"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "regexp"
 "sync"
 "time"

 "github.com/vaibhav/pul/internal/model"
)

var ErrMissing=errors.New("fixture_missing")
var ErrIntegrity=errors.New("recording integrity invalid")
var label=regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,127}$")
var hexKey=regexp.MustCompile("^[0-9a-f]{64}$")
var receiptID=regexp.MustCompile("^rec_[0-9]{1,30}$")
const Namespace="recorded"
const maxRecords=512
const maxRecordBytes=4096
const retention=7*24*time.Hour

// Scope is explicitly selected by the local operator at startup, not by a request.
type Scope struct { App,Operation,Connection string }
type Store struct {
 mu sync.Mutex
 dir string
 key []byte
 scope Scope
}
type Record struct {
 Observation Observation `json:"observation"`
 RequestKey string `json:"requestKey"`
 ReceiptID string `json:"receiptId"`
 CreatedAt time.Time `json:"createdAt"`
 MAC string `json:"mac"`
}

func Open(dir,keyFile string,scope Scope)(*Store,error){
 if !label.MatchString(scope.App)||!label.MatchString(scope.Operation)||!label.MatchString(scope.Connection){return nil,ErrInvalid}
 d,err:=os.Lstat(dir);if err!=nil||!d.IsDir()||d.Mode().Perm()!=0700{return nil,ErrInvalid}
 f,err:=os.Lstat(keyFile);if err!=nil||!f.Mode().IsRegular()||f.Mode().Perm()!=0600||f.Size()!=64{return nil,ErrInvalid}
 raw,err:=os.ReadFile(keyFile);if err!=nil||!hexKey.Match(raw){return nil,ErrInvalid}
 key,err:=hex.DecodeString(string(raw));if err!=nil{return nil,ErrInvalid}
 return &Store{dir:dir,key:key,scope:scope},nil
}
func(s *Store) Allows(app model.App,op model.Operation,req model.ExecutionRequest)bool{
 return s!=nil&&app.ID==s.scope.App&&app.Status=="active"&&app.Environment=="local"&&app.TokenHash!=""&&req.Caller.App==app.ID&&op.Name==s.scope.Operation&&op.Risk==model.RiskRead&&op.ExecutionMode=="native"&&req.Operation==op.Name&&req.Connection==s.scope.Connection
}
func(s *Store) mac(v any)string{
 raw,err:=json.Marshal(v);if err!=nil{return ""}
 h:=hmac.New(sha256.New,s.key);h.Write(raw);return hex.EncodeToString(h.Sum(nil))
}
func(s *Store) requestKey(req model.ExecutionRequest,op model.Operation)string{
 return s.mac([]any{"pul-recording-key-v1",s.scope.App,s.scope.Operation,s.scope.Connection,model.Digest(op),req.Input})
}
func(s *Store) signature(r Record)string{r.MAC="";return s.mac([]any{"pul-recording-v1",r})}
func(s *Store) Capture(app model.App,op model.Operation,req model.ExecutionRequest,receipt string,out map[string]any)error{
 if !s.Allows(app,op,req)||(req.Mode!=""&&req.Mode!="live")||!receiptID.MatchString(receipt){return ErrInvalid}
 return s.capture(op,req,receipt,"success",out)
}
func(s *Store) CaptureFailure(app model.App,op model.Operation,req model.ExecutionRequest,receipt,outcome string)error{
 if !s.Allows(app,op,req)||(req.Mode!=""&&req.Mode!="live")||!receiptID.MatchString(receipt)||outcome=="success"{return ErrInvalid}
 return s.capture(op,req,receipt,outcome,nil)
}
func(s *Store) capture(op model.Operation,req model.ExecutionRequest,receipt,outcome string,out map[string]any)error{
 o,err:=Project(op,outcome,out);if err!=nil{return err}
 if o.Outcome=="success"&&o.Count==nil{return ErrInvalid}
 r:=Record{Observation:o,RequestKey:s.requestKey(req,op),ReceiptID:receipt,CreatedAt:time.Now().UTC()}
 if !hexKey.MatchString(r.RequestKey){return ErrInvalid}
 r.MAC=s.signature(r)
 raw,err:=json.Marshal(r);if err!=nil||len(raw)>maxRecordBytes{return ErrInvalid}
 s.mu.Lock();defer s.mu.Unlock()
 entries,err:=os.ReadDir(s.dir);if err!=nil{return ErrInvalid}
 if len(entries)>=maxRecords{return ErrInvalid}
 tmp,err:=os.CreateTemp(s.dir,".pending-");if err!=nil{return ErrInvalid}
 defer os.Remove(tmp.Name())
 if _,err=tmp.Write(raw);err!=nil{tmp.Close();return ErrInvalid}
 if err=tmp.Sync();err!=nil{tmp.Close();return ErrInvalid}
 if err=tmp.Close();err!=nil{return ErrInvalid}
 // Publish atomically without replacing an earlier recording.
 if err=os.Link(tmp.Name(),filepath.Join(s.dir,r.RequestKey+".json"));err!=nil{return ErrInvalid}
 return nil
}
func(s *Store) Replay(app model.App,op model.Operation,req model.ExecutionRequest)(Record,error){
 if !s.Allows(app,op,req)||req.Mode!="replay"||req.FixtureNamespace!=Namespace{return Record{},ErrInvalid}
 key:=s.requestKey(req,op);if !hexKey.MatchString(key){return Record{},ErrInvalid}
 s.mu.Lock();defer s.mu.Unlock()
 path:=filepath.Join(s.dir,key+".json")
 info,err:=os.Lstat(path);if os.IsNotExist(err){return Record{},ErrMissing}
 if err!=nil||!info.Mode().IsRegular()||info.Mode().Perm()!=0600||info.Size()>maxRecordBytes{return Record{},ErrIntegrity}
 f,err:=os.Open(path);if err!=nil{return Record{},ErrIntegrity};defer f.Close()
 raw,err:=io.ReadAll(io.LimitReader(f,maxRecordBytes+1));if err!=nil||len(raw)>maxRecordBytes{return Record{},ErrIntegrity}
 var r Record
 if json.Unmarshal(raw,&r)!=nil||r.RequestKey!=key||!receiptID.MatchString(r.ReceiptID)||!hmac.Equal([]byte(r.MAC),[]byte(s.signature(r)))||r.CreatedAt.After(time.Now())||time.Since(r.CreatedAt)>retention||CheckContract(r.Observation,op)!=nil||!validObservation(r.Observation){return Record{},ErrIntegrity}
 return r,nil
}
func validObservation(o Observation)bool{
 switch o.Outcome{
 case "success":return o.Count!=nil&&*o.Count>=0&&*o.Count<=1000000
 case "timeout","rate_limited","provider_error":return o.Count==nil
 }
 return false
}
func(r Record) ErrorCode()string{
 switch r.Observation.Outcome{case "timeout":return "fixture_timeout";case "rate_limited":return "fixture_rate_limited";case "provider_error":return "fixture_provider_error"};return ""
}
func(r Record) Output()map[string]any{
 result:=map[string]any{};if r.Observation.Count!=nil{result["count"]=*r.Observation.Count}
 return map[string]any{"mode":"replay","source":"recorded","simulated":true,"result":result}
}
