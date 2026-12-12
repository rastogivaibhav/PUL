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
}
type record struct{ Connection; Token string `json:"token"`; RefreshToken string `json:"refreshToken,omitempty"`; RefreshExpiresAt *time.Time `json:"refreshExpiresAt,omitempty"`; OAuthClientID string `json:"oauthClientId,omitempty"` }
type Manager struct{mu sync.Mutex; store secret.Store; github func(string)ScopedConnector; providers map[string]tokenProvider; oauth *oauthClient; pending map[string]oauthPending; locks [64]sync.Mutex}
func New(st secret.Store,factory func(string)ScopedConnector)*Manager{return &Manager{store:st,github:factory,providers:map[string]tokenProvider{"github":{factory:factory,defaultOperation:"repo.github.search_code"}},pending:make(map[string]oauthPending)}}
// Bounded lock stripes serialize each connection without a growing lock map.
func(m *Manager) lock(id string)func(){h:=fnv.New32a();h.Write([]byte(id));l:=&m.locks[h.Sum32()%uint32(len(m.locks))];l.Lock();return l.Unlock}
type tokenProvider struct{factory func(string)ScopedConnector;defaultOperation string}
// RegisterTokenProvider is startup-only configuration; the map is immutable once serving.
func(m *Manager) RegisterTokenProvider(name,defaultOperation string,factory func(string)ScopedConnector)error{
 if name!="gmail"&&name!="slack"||factory==nil{return errors.New("unsupported token provider")}
 if _,exists:=m.providers[name];exists{return errors.New("provider already registered")}
 m.providers[name]=tokenProvider{factory:factory,defaultOperation:defaultOperation};return nil
}
var namedID=regexp.MustCompile("^(github|gmail|slack):[a-z][a-z0-9_-]{0,63}$")
func(m *Manager) provider(id string)(tokenProvider,string,bool){
 name,_,ok:=strings.Cut(id,":");if !ok||!namedID.MatchString(id){return tokenProvider{},"",false}
 p,ok:=m.providers[name];return p,name,ok
}
var githubName=regexp.MustCompile("^github:[a-z][a-z0-9_-]{0,63}$")
func key(id string)string{return "connection/"+id}
func validToken(token string)bool{return token!=""&&len(token)<=4096&&strings.TrimSpace(token)==token&&!strings.ContainsAny(token,"\r\n\x00")}
func (m *Manager) load(id string)(record,error){
 var rec record
 _,provider,ok:=m.provider(id);if !ok{return rec,errors.New("invalid connection ID")}
 b,ok,err:=m.store.Get(key(id));if err!=nil{return rec,errors.New("credential store unavailable")};if !ok{return rec,errors.New("connection missing")}
 if json.Unmarshal(b,&rec)!=nil||rec.ID!=id||rec.Provider!=provider||rec.CredentialRef!=key(id){return record{},errors.New("invalid connection record")}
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
 account,scopes,err:=c.VerifyIdentity(ctx);if err!=nil||account==""{return Connection{},errors.New("provider identity verification failed")}
 spec.AuthType="api_token";spec.AccountID=account;spec.Scopes=scopes;spec.CredentialRef=key(spec.ID);spec.Version=1;spec.Status="active"
 if err:=m.save(record{Connection:spec,Token:token});err!=nil{return Connection{},err};return spec,nil
}
func(m *Manager) List()([]Connection,error){
 keys,err:=m.store.List("connection/");if err!=nil{return nil,errors.New("credential store unavailable")}
 sort.Strings(keys);out:=make([]Connection,0,len(keys))
 for _,k:=range keys{id:=strings.TrimPrefix(k,"connection/");unlock:=m.lock(id);rec,err:=m.load(id);unlock();if err!=nil{return nil,err};out=append(out,rec.Connection)}
 return out,nil
}
func(m *Manager) Resolve(id string,app model.App,op model.Operation)(connector.Connector,error){return m.ResolveContext(context.Background(),id,app,op)}
func(m *Manager) ResolveContext(ctx context.Context,id string,app model.App,op model.Operation)(connector.Connector,error){c,_,err:=m.ResolveBound(ctx,id,app,op);return c,err}
func(m *Manager) ResolveBound(ctx context.Context,id string,app model.App,op model.Operation)(connector.Connector,string,error){
 defer m.lock(id)()
 rec,err:=m.load(id);if err!=nil{return nil,"",err}
 if app.Status!="active"||rec.AppID!=app.ID||rec.Environment!=app.Environment||op.Provider!=rec.Provider||!slices.Contains(rec.Operations,op.Name){return nil,"",errors.New("connection not authorized")}
 if err:=m.ensureToken(ctx,&rec);err!=nil{return nil,"",err}
 return m.providers[rec.Provider].factory(rec.Token),model.Digest([]any{rec.ID,rec.AccountID,rec.Version}),nil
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
 account,scopes,err:=m.providers[rec.Provider].factory(token).VerifyIdentity(ctx);if err!=nil||account!=rec.AccountID{return Connection{},errors.New("replacement must verify same provider account")}
 rec.Token=token;rec.Scopes=scopes;rec.ExpiresAt=expiry;rec.Version++
 if err=m.save(rec);err!=nil{return Connection{},err};return rec.Connection,nil
}
func(m *Manager) Test(ctx context.Context,id string)(Connection,error){
 defer m.lock(id)()
 rec,err:=m.load(id);if err!=nil{return Connection{},err}
 if err:=m.ensureToken(ctx,&rec);err!=nil{return Connection{},err}
 account,_,err:=m.providers[rec.Provider].factory(rec.Token).VerifyIdentity(ctx);if err!=nil||account!=rec.AccountID{return Connection{},errors.New("provider identity verification failed")}
 return rec.Connection,nil
}

// MigrateVault copies only the explicitly selected provider's existing
// encrypted token. It does not delete legacy data or fall back to env.
func(m *Manager) MigrateVault(ctx context.Context,spec Connection)(Connection,error){
 _,provider,ok:=m.provider(spec.ID);if !ok||provider!=spec.Provider{return Connection{},errors.New("invalid migration provider")}
 raw,exists,err:=m.store.Get("connector/"+provider+"/token")
 if err!=nil||!exists||!validToken(string(raw)){return Connection{},errors.New("legacy vault credential unavailable")}
 return m.Create(ctx,spec,string(raw))
}

// LocalStatus inspects only stored metadata. Never refresh or call provider.
func(m *Manager) LocalStatus(id,app string,now time.Time)string{
 defer m.lock(id)()
 rec,err:=m.load(id);if err!=nil||app!=""&&rec.AppID!=app{return "missing"}
 if rec.Status!="active"{return "inactive"}
 if rec.ExpiresAt!=nil&&!now.Before(*rec.ExpiresAt){return "expired"}
 if !validToken(rec.Token){return "missing"}
 return "configured"
}

// RecordingBinding checks current local connection metadata without refreshing or calling the provider.
func(m *Manager) RecordingBinding(id string,app model.App,op model.Operation)(string,error){
 defer m.lock(id)()
 rec,err:=m.load(id);if err!=nil||app.Status!="active"||rec.AppID!=app.ID||rec.Environment!=app.Environment||op.Provider!=rec.Provider||!slices.Contains(rec.Operations,op.Name)||rec.Status!="active"||!validToken(rec.Token)||(rec.ExpiresAt!=nil&&!time.Now().Before(*rec.ExpiresAt)){return "",errors.New("recording connection unavailable")}
 return model.Digest([]any{rec.ID,rec.AccountID,rec.Version}),nil
}
