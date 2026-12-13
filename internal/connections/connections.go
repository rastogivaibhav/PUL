package connections

import (
 "context"
 "hash/fnv"
 "encoding/json"
 "errors"
 "regexp"
 "slices"
 "sort"
 "strings"
 "sync"
 "time"

 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/secret"
)

type ScopedConnector interface{
 connector.Connector
 VerifyIdentity(context.Context)(string,[]string,error)
}

type Connection struct{
 ID string `json:"id"`
 Provider string `json:"provider"`
 Environment string `json:"environment"`
 AppID string `json:"appId"`
 CredentialRef string `json:"credentialRef"`
 AccountID string `json:"accountId"`
 Scopes []string `json:"scopes"`
 Operations []string `json:"operations"`
 Status string `json:"status"`
 Version uint64 `json:"version"`
 ExpiresAt *time.Time `json:"expiresAt,omitempty"`
 AuthType string `json:"authType,omitempty"`
 ReviewDigest string `json:"reviewDigest,omitempty"`
}
type record struct{ Connection; Token string `json:"token"`; RefreshToken string `json:"refreshToken,omitempty"`; RefreshExpiresAt *time.Time `json:"refreshExpiresAt,omitempty"`; OAuthClientID string `json:"oauthClientId,omitempty"` }
type Manager struct{mu sync.Mutex; store secret.Store; github func(string)ScopedConnector; providers map[string]tokenProvider; oauth *oauthClient; pending map[string]oauthPending; locks [64]sync.Mutex}
func New(st secret.Store,factory func(string)ScopedConnector)*Manager{return &Manager{store:st,github:factory,providers:map[string]tokenProvider{"github":{factory:factory,defaultOperation:"repo.github.search_code"}},pending:make(map[string]oauthPending)}}
// Bounded lock stripes serialize each connection without a growing lock map.
func(m *Manager) lock(id string)func(){h:=fnv.New32a();h.Write([]byte(id));l:=&m.locks[h.Sum32()%uint32(len(m.locks))];l.Lock();return l.Unlock}
type tokenProvider struct{factory func(string)ScopedConnector;defaultOperation string;reviewDigest string}
// RegisterTokenProvider is startup-only configuration; the map is immutable once serving.
func(m *Manager) RegisterTokenProvider(name,defaultOperation string,factory func(string)ScopedConnector)error{
 if name!="gmail"&&name!="slack"||factory==nil{return errors.New("unsupported token provider")}
 if _,exists:=m.providers[name];exists{return errors.New("provider already registered")}
 m.providers[name]=tokenProvider{factory:factory,defaultOperation:defaultOperation};return nil
}
var namedID=regexp.MustCompile("^[a-z][a-z0-9_]{0,39}:[a-z][a-z0-9_-]{0,63}$")
func(m *Manager) provider(id string)(tokenProvider,string,bool){
 name,_,ok:=strings.Cut(id,":");if !ok||!namedID.MatchString(id){return tokenProvider{},"",false}
 p,ok:=m.providers[name];return p,name,ok
}
var githubName=regexp.MustCompile("^github:[a-z][a-z0-9_-]{0,63}$")
func key(id string)string{return "connection/"+id}
func validToken(token string)bool{return token!=""&&len(token)<=4096&&strings.TrimSpace(token)==token&&!strings.ContainsAny(token,"\r\n\x00")}
func (m *Manager) load(id string)(record,error){
 var rec record
 provider,_,ok:=strings.Cut(id,":");if !ok||!namedID.MatchString(id){return rec,errors.New("invalid connection ID")}
 b,ok,err:=m.store.Get(key(id));if err!=nil{return rec,errors.New("credential store unavailable")};if !ok{return rec,errors.New("connection missing")}
 if json.Unmarshal(b,&rec)!=nil||rec.ID!=id||rec.Provider!=provider||rec.CredentialRef!=key(id){return record{},errors.New("invalid connection record")}
 if rec.AuthType=="reviewed_bearer"{if !connector.ValidReviewDigest(rec.ReviewDigest){return record{},errors.New("invalid reviewed connection")}}else{p,ok:=m.providers[provider];if !ok||p.reviewDigest!=""||rec.ReviewDigest!=""{return record{},errors.New("invalid connection provider")}}
 return rec,nil
}
func(m *Manager) save(rec record)error{
 b,err:=json.Marshal(rec);if err!=nil{return err}
 if err:=m.store.Put(key(rec.ID),b);err!=nil{return errors.New("credential persistence failed")}
 return nil
}
func(m *Manager) Create(ctx context.Context,spec Connection,token string)(Connection,error){
 defer m.lock(spec.ID)()
 p,provider,ok:=m.provider(spec.ID)
 if !ok||spec.Provider!=provider||spec.AppID==""||spec.Environment==""||!validToken(token){return Connection{},errors.New("invalid connection or credential")}
 if spec.ExpiresAt!=nil&&!time.Now().Before(*spec.ExpiresAt){return Connection{},errors.New("credential expired")}
 if _,exists,err:=m.store.Get(key(spec.ID));err!=nil||exists{return Connection{},errors.New("connection exists or store unavailable")}
 c:=p.factory(token)
 if len(spec.Operations)==0{if p.defaultOperation==""{return Connection{},errors.New("explicit operation grant required")};spec.Operations=[]string{p.defaultOperation}}
 for _,op:=range spec.Operations{if !slices.ContainsFunc(c.Operations(),func(v model.Operation)bool{return v.Name==op}){return Connection{},errors.New("unsupported connection operation")}}
 if p.reviewDigest!=""{
  if !connector.ValidReviewedBearer(token)||len(spec.Operations)==0{return Connection{},errors.New("invalid reviewed bearer binding")}
  spec.AuthType="reviewed_bearer";spec.ReviewDigest=p.reviewDigest;spec.AccountID="operator-bound:"+p.reviewDigest;spec.Scopes=nil
 }else{
  account,scopes,err:=c.VerifyIdentity(ctx);if err!=nil||account==""{return Connection{},errors.New("provider identity verification failed")};spec.AuthType="api_token";spec.ReviewDigest="";spec.AccountID=account;spec.Scopes=scopes
 }
 spec.CredentialRef=key(spec.ID);spec.Version=1;spec.Status="active"
 if err:=m.save(record{Connection:spec,Token:token});err!=nil{return Connection{},err};return spec,nil
}
func(m *Manager) List()([]Connection,error){
 keys,err:=m.store.List("connection/");if err!=nil{return nil,errors.New("credential store unavailable")}
 sort.Strings(keys);out:=make([]Connection,0,len(keys))
 for _,k:=range keys{id:=strings.TrimPrefix(k,"connection/");unlock:=m.lock(id);rec,err:=m.load(id);unlock();if err!=nil{return nil,err};if rec.ReviewDigest!=""{if p,ok:=m.providers[rec.Provider];!ok||p.reviewDigest!=rec.ReviewDigest{if rec.Status=="active"{rec.Status="review_unavailable"}}};out=append(out,rec.Connection)}
 return out,nil
}
func(m *Manager) Resolve(id string,app model.App,op model.Operation)(connector.Connector,error){return m.ResolveContext(context.Background(),id,app,op)}
func(m *Manager) ResolveContext(ctx context.Context,id string,app model.App,op model.Operation)(connector.Connector,error){c,_,err:=m.ResolveBound(ctx,id,app,op);return c,err}
func(m *Manager) ResolveBound(ctx context.Context,id string,app model.App,op model.Operation)(connector.Connector,string,error){
 defer m.lock(id)()
 rec,err:=m.load(id);if err!=nil{return nil,"",err}
 if app.Status!="active"||rec.AppID!=app.ID||rec.Environment!=app.Environment||op.Provider!=rec.Provider||!slices.Contains(rec.Operations,op.Name){return nil,"",errors.New("connection not authorized")}
 p,ok:=m.providers[rec.Provider];if !ok||!reviewMatches(p,rec,op){return nil,"",errors.New("review changed or unavailable")}
 if err:=m.ensureToken(ctx,&rec);err!=nil{return nil,"",err}
 return p.factory(rec.Token),connectionBinding(rec),nil
}
func(m *Manager) Revoke(id string)(Connection,error){
 defer m.lock(id)()
 rec,err:=m.load(id);if err!=nil{return Connection{},err}
 if rec.Status=="revoked"{return rec.Connection,nil}
 rec.Status="revoked";rec.Token="";rec.RefreshToken="";rec.RefreshExpiresAt=nil;rec.Version++
 if err=m.save(rec);err!=nil{return Connection{},err};return rec.Connection,nil
}
func(m *Manager) Rotate(ctx context.Context,id,token string,expiry *time.Time)(Connection,error){
 defer m.lock(id)()
 rec,err:=m.load(id);if err!=nil{return Connection{},err}
 if rec.Status!="active"||rec.AuthType=="oauth"||!validToken(token)||(expiry!=nil&&!time.Now().Before(*expiry)){return Connection{},errors.New("rotation not permitted")}
 p,ok:=m.providers[rec.Provider];if !ok||p.reviewDigest!=rec.ReviewDigest{return Connection{},errors.New("review changed or unavailable")}
 if p.reviewDigest!=""{if !connector.ValidReviewedBearer(token){return Connection{},errors.New("invalid reviewed bearer")}}else{account,scopes,err:=p.factory(token).VerifyIdentity(ctx);if err!=nil||account!=rec.AccountID{return Connection{},errors.New("replacement must verify same provider account")};rec.Scopes=scopes}
 rec.Token=token;rec.ExpiresAt=expiry;rec.Version++
 if err=m.save(rec);err!=nil{return Connection{},err};return rec.Connection,nil
}
func(m *Manager) Test(ctx context.Context,id string)(Connection,error){
 defer m.lock(id)()
 rec,err:=m.load(id);if err!=nil{return Connection{},err}
 if err:=m.ensureToken(ctx,&rec);err!=nil{return Connection{},err}
 p,ok:=m.providers[rec.Provider];if !ok||p.reviewDigest!=rec.ReviewDigest{return Connection{},errors.New("review changed or unavailable")}
 if p.reviewDigest!=""{if !connector.ValidReviewedBearer(rec.Token){return Connection{},errors.New("invalid reviewed bearer")};return rec.Connection,nil}
 account,_,err:=p.factory(rec.Token).VerifyIdentity(ctx);if err!=nil||account!=rec.AccountID{return Connection{},errors.New("provider identity verification failed")}
 return rec.Connection,nil
}

// MigrateVault copies only the explicitly selected provider's existing
// encrypted token. It does not delete legacy data or fall back to env.
func(m *Manager) MigrateVault(ctx context.Context,spec Connection)(Connection,error){
 p,provider,ok:=m.provider(spec.ID);if !ok||provider!=spec.Provider||p.reviewDigest!=""{return Connection{},errors.New("invalid migration provider")}
 raw,exists,err:=m.store.Get("connector/"+provider+"/token")
 if err!=nil||!exists||!validToken(string(raw)){return Connection{},errors.New("legacy vault credential unavailable")}
 return m.Create(ctx,spec,string(raw))
}

// LocalStatus inspects only stored metadata. Never refresh or call provider.
func(m *Manager) LocalStatus(id,app string,now time.Time)string{
 defer m.lock(id)()
 rec,err:=m.load(id);if err!=nil||app!=""&&rec.AppID!=app{return "missing"}
 if p,ok:=m.providers[rec.Provider];!ok||p.reviewDigest!=rec.ReviewDigest{return "inactive"}
 if rec.Status!="active"{return "inactive"}
 if rec.ExpiresAt!=nil&&!now.Before(*rec.ExpiresAt){return "expired"}
 if !validToken(rec.Token){return "missing"}
 return "configured"
}

// RecordingBinding checks current local connection metadata without refreshing or calling the provider.
func(m *Manager) RecordingBinding(id string,app model.App,op model.Operation)(string,error){
 defer m.lock(id)()
 rec,err:=m.load(id);if err!=nil||app.Status!="active"||rec.AppID!=app.ID||rec.Environment!=app.Environment||op.Provider!=rec.Provider||!slices.Contains(rec.Operations,op.Name)||rec.Status!="active"||!validToken(rec.Token)||(rec.ExpiresAt!=nil&&!time.Now().Before(*rec.ExpiresAt)){return "",errors.New("recording connection unavailable")}
 p,ok:=m.providers[rec.Provider];if !ok||!reviewMatches(p,rec,op){return "",errors.New("review changed or unavailable")}
 return connectionBinding(rec),nil
}

// RegisterReviewedProvider is startup-only, with a fixed operator-reviewed
// contract and no mutable network-derived provider registration.
func(m *Manager) RegisterReviewedProvider(name,digest string,factory func(string)ScopedConnector)error{
 if !namedID.MatchString(name+":review")||!connector.ValidReviewDigest(digest)||factory==nil{return errors.New("invalid reviewed provider")}
 if _,ok:=m.providers[name];ok{return errors.New("provider already registered")}
 switch name{case "github","gmail","slack","jira","servicenow","rest","ons","environment_agency","companies_house":return errors.New("reserved native provider")}
 c:=factory("");if c==nil||c.Provider()!=name{return errors.New("invalid reviewed factory")}
 ops:=c.Operations();if len(ops)==0||len(ops)>256{return errors.New("invalid reviewed operations")}
 for _,op:=range ops{if op.Provider!=name||op.ReviewDigest!=digest||op.ExecutionMode!="native"||op.ApprovalDefault!=model.ApprovalRequired{return errors.New("invalid reviewed operation contract")}}
 m.providers[name]=tokenProvider{factory:factory,reviewDigest:digest};return nil
}
func reviewMatches(p tokenProvider,rec record,op model.Operation)bool{
 if p.reviewDigest==""{return rec.ReviewDigest==""&&op.ReviewDigest==""}
 if rec.AuthType!="reviewed_bearer"||rec.ReviewDigest!=p.reviewDigest||op.ReviewDigest!=p.reviewDigest||!connector.ValidReviewedBearer(rec.Token){return false}
 for _,candidate:=range p.factory("").Operations(){if candidate.Name==op.Name&&model.Digest(candidate)==model.Digest(op){return true}}
 return false
}
func connectionBinding(rec record)string{
 if rec.ReviewDigest!=""{return model.Digest([]any{"reviewed-bearer-v1",rec.ID,rec.AppID,rec.Environment,rec.Version,rec.ReviewDigest})}
 return model.Digest([]any{rec.ID,rec.AccountID,rec.Version})
}
