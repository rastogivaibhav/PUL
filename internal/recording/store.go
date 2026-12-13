package recording

import (
 "crypto/hmac"
 "crypto/aes"
 "crypto/cipher"
 "crypto/rand"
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
 "github.com/vaibhav/pul/internal/secret"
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
 previous []byte
 scope Scope
 lease *os.File
}
type Record struct {
 Observation Observation `json:"observation"`
 RequestKey string `json:"requestKey"`
 ReceiptID string `json:"receiptId"`
 CreatedAt time.Time `json:"createdAt"`
 MAC string `json:"mac"`
}

func Open(dir,keyFile string,scope Scope,previousFile ...string)(*Store,error){
 if !label.MatchString(scope.App)||!label.MatchString(scope.Operation)||!label.MatchString(scope.Connection){return nil,ErrInvalid}
 d,err:=os.Lstat(dir);if err!=nil||!d.IsDir()||d.Mode().Perm()!=0700{return nil,ErrInvalid}
 key,err:=readKey(keyFile);if err!=nil{return nil,err}
 s:=&Store{dir:dir,key:key,scope:scope}
 if len(previousFile)>1{return nil,ErrInvalid}
 if len(previousFile)==1&&previousFile[0]!=""{s.previous,err=readKey(previousFile[0]);if err!=nil||hmac.Equal(key,s.previous){return nil,ErrInvalid}}
 lease,err:=secret.AcquireLease(filepath.Join(dir,"recordings"));if err!=nil{return nil,ErrIntegrity};s.lease=lease
 if err=s.verifyDirectory();err!=nil{s.Close();return nil,err}
 if _,err=s.Prune(time.Now().UTC());err!=nil{s.Close();return nil,err}
 return s,nil
}
// Close releases the exclusive directory lease. No operation may use a closed store.
func(s *Store) Close()error{
 s.mu.Lock();defer s.mu.Unlock()
 if s.lease==nil{return nil};err:=s.lease.Close();s.lease=nil;return err
}
const leaseName=".pul-vault.lock"
func readKey(path string)([]byte,error){
 f,err:=os.Lstat(path);if err!=nil||!f.Mode().IsRegular()||f.Mode().Perm()!=0600||f.Size()!=64{return nil,ErrInvalid}
 f2,err:=os.Open(path);if err!=nil{return nil,ErrInvalid};defer f2.Close()
 opened,err:=f2.Stat();if err!=nil||!os.SameFile(f,opened)||opened.Mode().Perm()!=0600{return nil,ErrInvalid}
 raw,err:=io.ReadAll(io.LimitReader(f2,65));if err!=nil||!hexKey.Match(raw){return nil,ErrInvalid}
 key,err:=hex.DecodeString(string(raw));if err!=nil{return nil,ErrInvalid};return key,nil
}
func(s *Store) Allows(app model.App,op model.Operation,req model.ExecutionRequest)bool{
 return s!=nil&&app.ID==s.scope.App&&app.Status=="active"&&app.Environment=="local"&&app.TokenHash!=""&&req.Caller.App==app.ID&&op.Name==s.scope.Operation&&op.Risk==model.RiskRead&&op.ExecutionMode=="native"&&req.Operation==op.Name&&req.Connection==s.scope.Connection
}
func mac(key []byte,v any)string{
 raw,err:=json.Marshal(v);if err!=nil{return ""}
 h:=hmac.New(sha256.New,key);h.Write(raw);return hex.EncodeToString(h.Sum(nil))
}
func(s *Store) requestKey(key []byte,req model.ExecutionRequest,op model.Operation,binding string)string{
 return mac(key,[]any{"pul-recording-key-v2",s.scope.App,s.scope.Operation,s.scope.Connection,binding,model.Digest(op),req.Input})
}
func signature(key []byte,r Record)string{r.MAC="";return mac(key,[]any{"pul-recording-v2",r})}
var bindingPattern=regexp.MustCompile("^sha256:[0-9a-f]{64}$")
func aead(key []byte)(cipher.AEAD,error){
 h:=hmac.New(sha256.New,key);h.Write([]byte("pul-recording-encryption-v2"))
 block,err:=aes.NewCipher(h.Sum(nil));if err!=nil{return nil,err};return cipher.NewGCM(block)
}
type envelope struct{ Version int `json:"version"`; Nonce []byte `json:"nonce"`; Ciphertext []byte `json:"ciphertext"` }
func seal(key []byte,r Record)([]byte,error){
 a,err:=aead(key);if err!=nil{return nil,err};nonce:=make([]byte,a.NonceSize());if _,err=rand.Read(nonce);err!=nil{return nil,err}
 raw,err:=json.Marshal(r);if err!=nil{return nil,err}
 return json.Marshal(envelope{2,nonce,a.Seal(nil,nonce,raw,[]byte(r.RequestKey))})
}
func unseal(key []byte,name string,raw []byte)(Record,error){
 var e envelope;var r Record
 if json.Unmarshal(raw,&e)!=nil||e.Version!=2{return r,ErrIntegrity}
 a,err:=aead(key);if err!=nil||len(e.Nonce)!=a.NonceSize(){return r,ErrIntegrity}
 plain,err:=a.Open(nil,e.Nonce,e.Ciphertext,[]byte(name));if err!=nil||json.Unmarshal(plain,&r)!=nil||r.RequestKey!=name||!hmac.Equal([]byte(r.MAC),[]byte(signature(key,r)))||!receiptID.MatchString(r.ReceiptID)||!validObservation(r.Observation){return Record{},ErrIntegrity};return r,nil
}
func readRecord(path string)([]byte,error){
 info,err:=os.Lstat(path);if err!=nil{return nil,err};if !info.Mode().IsRegular()||info.Mode().Perm()!=0600||info.Size()>maxRecordBytes{return nil,ErrIntegrity}
 f,err:=os.Open(path);if err!=nil{return nil,err};defer f.Close()
 opened,err:=f.Stat();if err!=nil||!os.SameFile(info,opened)||opened.Mode().Perm()!=0600{return nil,ErrIntegrity}
 raw,err:=io.ReadAll(io.LimitReader(f,maxRecordBytes+1));if err!=nil||len(raw)>maxRecordBytes{return nil,ErrIntegrity};return raw,nil
}
func(s *Store) keys()[][]byte{if len(s.previous)>0{return [][]byte{s.key,s.previous}};return [][]byte{s.key}}
func(s *Store) Prune(now time.Time)(int,error){
 s.mu.Lock();defer s.mu.Unlock();if s.lease==nil{return 0,ErrInvalid};return s.prune(now)
}
func(s *Store) prune(now time.Time)(int,error){
 entries,err:=os.ReadDir(s.dir);if err!=nil{return 0,ErrInvalid};n:=0
 for _,e:=range entries{
  name:=e.Name();if len(name)!=69||name[64:]!=".json"||!hexKey.MatchString(name[:64]){continue}
  path:=filepath.Join(s.dir,name);raw,err:=readRecord(path);if err!=nil{continue}
  for _,key:=range s.keys(){r,err:=unseal(key,name[:64],raw);if err==nil{
   if now.Sub(r.CreatedAt)>retention{if os.Remove(path)!=nil{return n,ErrInvalid};n++};break
  }}
 };return n,nil
}
func(s *Store) Capture(app model.App,op model.Operation,req model.ExecutionRequest,receipt,binding string,out map[string]any)error{
 if !s.Allows(app,op,req)||(req.Mode!=""&&req.Mode!="live")||!receiptID.MatchString(receipt)||!bindingPattern.MatchString(binding){return ErrInvalid}
 return s.capture(op,req,receipt,binding,"success",out)
}
func(s *Store) CaptureFailure(app model.App,op model.Operation,req model.ExecutionRequest,receipt,binding,outcome string)error{
 if !s.Allows(app,op,req)||(req.Mode!=""&&req.Mode!="live")||!receiptID.MatchString(receipt)||!bindingPattern.MatchString(binding)||outcome=="success"{return ErrInvalid}
 return s.capture(op,req,receipt,binding,outcome,nil)
}
func(s *Store) capture(op model.Operation,req model.ExecutionRequest,receipt,binding,outcome string,out map[string]any)error{
 s.mu.Lock();defer s.mu.Unlock();if s.lease==nil{return ErrInvalid}
 o,err:=Project(op,outcome,out);if err!=nil{return err}
 if o.Outcome=="success"&&o.Count==nil{return ErrInvalid}
 r:=Record{Observation:o,RequestKey:s.requestKey(s.key,req,op,binding),ReceiptID:receipt,CreatedAt:time.Now().UTC()}
 if !hexKey.MatchString(r.RequestKey){return ErrInvalid}
 r.MAC=signature(s.key,r)
 raw,err:=seal(s.key,r);if err!=nil||len(raw)>maxRecordBytes{return ErrInvalid}
 if _,err:=s.prune(time.Now().UTC());err!=nil{return err}
 for _,key:=range s.keys(){if _,err:=os.Lstat(filepath.Join(s.dir,s.requestKey(key,req,op,binding)+".json"));!os.IsNotExist(err){return ErrInvalid}}
 entries,err:=os.ReadDir(s.dir);if err!=nil{return ErrInvalid}
 if len(entries)>=maxRecords+1{return ErrInvalid}
 tmp,err:=os.CreateTemp(s.dir,".pending-");if err!=nil{return ErrInvalid}
 defer os.Remove(tmp.Name())
 if _,err=tmp.Write(raw);err!=nil{tmp.Close();return ErrInvalid}
 if err=tmp.Sync();err!=nil{tmp.Close();return ErrInvalid}
 if err=tmp.Close();err!=nil{return ErrInvalid}
 // Publish atomically without replacing an earlier recording.
 if err=os.Link(tmp.Name(),filepath.Join(s.dir,r.RequestKey+".json"));err!=nil{return ErrInvalid}
 return nil
}
func(s *Store) Replay(app model.App,op model.Operation,req model.ExecutionRequest,binding string)(Record,error){
 if !s.Allows(app,op,req)||req.Mode!="replay"||req.FixtureNamespace!=Namespace||!bindingPattern.MatchString(binding){return Record{},ErrInvalid}
 s.mu.Lock();defer s.mu.Unlock();if s.lease==nil{return Record{},ErrInvalid}
 now:=time.Now().UTC();if _,err:=s.prune(now);err!=nil{return Record{},err}
 for _,key:=range s.keys(){
  name:=s.requestKey(key,req,op,binding);if !hexKey.MatchString(name){return Record{},ErrInvalid}
  raw,err:=readRecord(filepath.Join(s.dir,name+".json"));if os.IsNotExist(err){continue};if err!=nil{return Record{},ErrIntegrity}
  r,err:=unseal(key,name,raw);if err!=nil||r.CreatedAt.After(now)||now.Sub(r.CreatedAt)>retention||CheckContract(r.Observation,op)!=nil{return Record{},ErrIntegrity};return r,nil
 }
 return Record{},ErrMissing
}
func validObservation(o Observation)bool{
 switch o.Outcome{
 case "success":return o.Count!=nil&&*o.Count>=0&&*o.Count<=1000000
 case "timeout","rate_limited","provider_error","malformed_response":return o.Count==nil
 }
 return false
}
func(r Record) ErrorCode()string{
 switch r.Observation.Outcome{case "timeout":return "fixture_timeout";case "rate_limited":return "fixture_rate_limited";case "provider_error":return "fixture_provider_error";case "malformed_response":return "fixture_malformed_response"};return ""
}
func(r Record) Output()map[string]any{
 result:=map[string]any{};if r.Observation.Count!=nil{result["count"]=*r.Observation.Count}
 return map[string]any{"mode":"replay","source":"recorded","simulated":true,"result":result}
}

// Refuse startup over legacy plaintext, unknown-key, malformed or unrelated files.
// The operator must explicitly quarantine them; never silently delete unknown data.
func(s *Store) verifyDirectory()error{
 entries,err:=os.ReadDir(s.dir);if err!=nil||len(entries)>maxRecords+1{return ErrIntegrity}
 for _,e:=range entries{
  name:=e.Name();if name==leaseName{continue};if len(name)!=69||name[64:]!=".json"||!hexKey.MatchString(name[:64]){return ErrIntegrity}
  raw,err:=readRecord(filepath.Join(s.dir,name));if err!=nil{return ErrIntegrity}
  valid:=false;for _,key:=range s.keys(){if _,err:=unseal(key,name[:64],raw);err==nil{valid=true;break}}
  if !valid{return ErrIntegrity}
 };return nil
}
