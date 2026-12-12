package connections

import (
 "context"
 "crypto/rand"
 "crypto/sha256"
 "crypto/subtle"
 "encoding/base64"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "net/url"
 "regexp"
 "slices"
 "strconv"
 "strings"
 "time"

 "github.com/vaibhav/pul/internal/model"
)

var ErrReauth=errors.New("connection requires reauthentication")
const callbackPath="/v1/oauth/github/callback"
const maxPending=64

type OAuthConfig struct{ClientID,ClientSecret,RedirectURI string}
type oauthClient struct{ config OAuthConfig; authorizeURL,tokenURL string; http *http.Client }
type oauthPending struct{spec Connection; verifier string; expires time.Time; expectedVersion uint64; reauth bool}
type OAuthStart struct{AuthorizationURL string `json:"authorizationUrl"`;ExpiresAt time.Time `json:"expiresAt"`}
type tokenResponse struct{
 AccessToken string `json:"access_token"`
 RefreshToken string `json:"refresh_token"`
 TokenType string `json:"token_type"`
 ExpiresIn int64 `json:"expires_in"`
 RefreshExpiresIn int64 `json:"refresh_token_expires_in"`
 Scope string `json:"scope"`
 Error string `json:"error"`
}
var clientIDPattern=regexp.MustCompile("^[a-zA-Z0-9_-]{1,128}$")

// Only local, explicitly configured GitHub.com OAuth apps. Provider endpoints
// are constants; callers cannot choose arbitrary token exchange destinations.
func(m *Manager) ConfigureGitHubOAuth(cfg OAuthConfig)error{
 u,err:=url.Parse(cfg.RedirectURI)
 if err!=nil||u.Scheme!="http"||u.Hostname()!="127.0.0.1"||u.Port()==""||u.Path!=callbackPath||u.RawPath!=""||u.RawQuery!=""||u.Fragment!=""||u.User!=nil||u.ForceQuery||u.Opaque!=""{return errors.New("OAuth callback must be exact HTTP 127.0.0.1:<port>"+callbackPath)}
 port,err:=strconv.Atoi(u.Port());if err!=nil||port<1||port>65535||u.String()!=cfg.RedirectURI{return errors.New("invalid OAuth callback")}
 if !clientIDPattern.MatchString(cfg.ClientID)||!validToken(cfg.ClientSecret){return errors.New("OAuth client ID and secret required")}
 m.mu.Lock();defer m.mu.Unlock()
 if m.oauth!=nil{return errors.New("OAuth already configured")}
 m.oauth=&oauthClient{config:cfg,authorizeURL:"https://github.com/login/oauth/authorize",tokenURL:"https://github.com/login/oauth/access_token",http:&http.Client{Timeout:15*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}}
 return nil
}
func randomURLToken()(string,error){b:=make([]byte,32);if _,err:=rand.Read(b);err!=nil{return "",err};return base64.RawURLEncoding.EncodeToString(b),nil}
func(m *Manager) BeginOAuth(spec Connection)(OAuthStart,error){
 m.mu.Lock();defer m.mu.Unlock()
 if m.oauth==nil{return OAuthStart{},errors.New("GitHub OAuth app not configured")}
 if !githubName.MatchString(spec.ID)||spec.Provider!="github"||spec.AppID==""||spec.Environment==""{return OAuthStart{},errors.New("invalid connection")}
 c:=m.github("")
 if len(spec.Operations)==0{spec.Operations=[]string{"repo.github.search_code"}}
 for _,op:=range spec.Operations{if !slices.ContainsFunc(c.Operations(),func(v model.Operation)bool{return v.Name==op}){return OAuthStart{},errors.New("unsupported operation")}}
 now:=time.Now()
 for state,p:=range m.pending{if !now.Before(p.expires){delete(m.pending,state)}}
 if len(m.pending)>=maxPending{return OAuthStart{},errors.New("too many pending authorizations")}
 for _,p:=range m.pending{if p.spec.ID==spec.ID{return OAuthStart{},errors.New("authorization already pending")}}
 p:=oauthPending{spec:spec,expires:now.Add(5*time.Minute)}
 if _,exists,err:=m.store.Get(key(spec.ID));err!=nil{return OAuthStart{},errors.New("credential store unavailable")}else if exists{
  old,err:=m.load(spec.ID);if err!=nil{return OAuthStart{},err}
  if old.AuthType!="oauth"||old.Status=="revoked"||old.AppID!=spec.AppID||old.Environment!=spec.Environment||!slices.Equal(old.Operations,spec.Operations){return OAuthStart{},errors.New("existing connection cannot be rebound")}
  p.reauth=true;p.expectedVersion=old.Version
 }
 state,err:=randomURLToken();if err!=nil{return OAuthStart{},err}
 p.verifier,err=randomURLToken();if err!=nil{return OAuthStart{},err}
 challenge:=sha256.Sum256([]byte(p.verifier))
 q:=url.Values{"client_id":{m.oauth.config.ClientID},"redirect_uri":{m.oauth.config.RedirectURI},"state":{state},"code_challenge":{base64.RawURLEncoding.EncodeToString(challenge[:])},"code_challenge_method":{"S256"},"scope":{"offline_access"}}
 m.pending[state]=p
 return OAuthStart{AuthorizationURL:m.oauth.authorizeURL+"?"+q.Encode(),ExpiresAt:p.expires},nil
}

// FinishOAuth is called by the loopback callback. State is single-use, and
// the original app/environment/operation grant cannot be changed by callback data.
func(m *Manager) FinishOAuth(ctx context.Context,callback string,authorized func(Connection)bool)(Connection,error){
 m.mu.Lock();defer m.mu.Unlock()
 if m.oauth==nil{return Connection{},errors.New("OAuth unavailable")}
 u,err:=url.Parse(callback)
 if err!=nil||u.User!=nil||u.Fragment!=""||u.Opaque!=""{return Connection{},errors.New("invalid OAuth callback")}
 q,err:=url.ParseQuery(u.RawQuery);if err!=nil{return Connection{},errors.New("invalid callback query")}
 u.RawQuery="";u.ForceQuery=false
 if u.String()!=m.oauth.config.RedirectURI{return Connection{},errors.New("OAuth redirect mismatch")}
 if len(q["state"])!=1||len(q["code"])>1||len(q["error"])>1{return Connection{},errors.New("invalid OAuth callback")}
 state:=q.Get("state");p,ok:=m.pending[state]
 if !ok||subtle.ConstantTimeCompare([]byte(state),[]byte(q.Get("state")))!=1{return Connection{},errors.New("OAuth state mismatch")}
 delete(m.pending,state)
 if !time.Now().Before(p.expires)||q.Get("error")!=""||len(q["code"])!=1||!validToken(q.Get("code"))||authorized==nil||!authorized(p.spec){return Connection{},errors.New("OAuth authorization expired or denied")}
 var old record
 if p.reauth {
  old,err=m.load(p.spec.ID)
  if err!=nil||old.Version!=p.expectedVersion||old.Status=="revoked"{return Connection{},errors.New("connection changed during authorization")}
 }else if _,exists,e:=m.store.Get(key(p.spec.ID));e!=nil||exists{return Connection{},errors.New("connection changed during authorization")}
 tokens,err:=m.oauth.exchange(ctx,url.Values{"grant_type":{"authorization_code"},"code":{q.Get("code")},"redirect_uri":{m.oauth.config.RedirectURI},"code_verifier":{p.verifier}})
 if err!=nil{return Connection{},err}
 account,scopes,err:=m.github(tokens.AccessToken).VerifyIdentity(ctx)
 if err!=nil||account==""||p.reauth&&account!=old.AccountID{return Connection{},errors.New("OAuth account verification failed")}
 rec:=record{Connection:p.spec,OAuthClientID:m.oauth.config.ClientID}
 rec.AccountID=account;rec.CredentialRef=key(rec.ID);rec.AuthType="oauth";rec.Status="active";rec.Version=1
 if p.reauth{rec.Version=old.Version+1}
 rec.applyTokens(tokens,scopes)
 if err:=m.save(rec);err!=nil{return Connection{},err}
 delete(m.refreshBlocked,rec.ID)
 return rec.Connection,nil
}
func(c *oauthClient) exchange(ctx context.Context,form url.Values)(tokenResponse,error){
 var token tokenResponse
 form.Set("client_id",c.config.ClientID);form.Set("client_secret",c.config.ClientSecret)
 req,err:=http.NewRequestWithContext(ctx,"POST",c.tokenURL,strings.NewReader(form.Encode()))
 if err!=nil{return token,errors.New("OAuth request failed")}
 req.Header.Set("Content-Type","application/x-www-form-urlencoded");req.Header.Set("Accept","application/json")
 resp,err:=c.http.Do(req);if err!=nil{return token,errors.New("OAuth exchange outcome unknown")};defer resp.Body.Close()
 raw,err:=io.ReadAll(io.LimitReader(resp.Body,64<<10+1));if err!=nil||len(raw)>64<<10||json.Unmarshal(raw,&token)!=nil{return tokenResponse{},errors.New("invalid OAuth response")}
 if token.Error=="invalid_grant"||token.Error=="bad_refresh_token"||token.Error=="expired_token"{return tokenResponse{},ErrReauth}
 if resp.StatusCode!=200||token.Error!=""||!strings.EqualFold(token.TokenType,"bearer")||!validToken(token.AccessToken)||!validToken(token.RefreshToken)||token.ExpiresIn<=60||token.ExpiresIn>366*24*3600||token.RefreshExpiresIn<=0||token.RefreshExpiresIn>366*24*3600{return tokenResponse{},errors.New("OAuth token exchange rejected or invalid")}
 return token,nil
}
func(r *record) applyTokens(t tokenResponse,scopes []string){
 now:=time.Now().UTC();expires:=now.Add(time.Duration(t.ExpiresIn)*time.Second);refreshExpires:=now.Add(time.Duration(t.RefreshExpiresIn)*time.Second)
 r.Token=t.AccessToken;r.RefreshToken=t.RefreshToken;r.ExpiresAt=&expires;r.RefreshExpiresAt=&refreshExpires
 if t.Scope!=""{r.Scopes=strings.FieldsFunc(t.Scope,func(c rune)bool{return c==','||c==' '})}else{r.Scopes=scopes}
}
func(m *Manager) requireReauth(rec *record)error{
 rec.Status="reauth_required";rec.Token="";rec.RefreshToken="";rec.RefreshExpiresAt=nil;rec.Version++
 m.refreshBlocked[rec.ID]=true
 if err:=m.save(*rec);err!=nil{return fmt.Errorf("%w: credential state persistence failed",ErrReauth)}
 delete(m.refreshBlocked,rec.ID)
 return ErrReauth
}
// All lifecycle operations share the existing single-runtime manager lock.
// This provides a single refresh per connection, conservatively serializing
// unrelated connection mutations as well. Persist the consumed-token intent
// before making the refresh request; a crash cannot blindly reuse it.
func(m *Manager) ensureToken(ctx context.Context,rec *record)error{
 if m.refreshBlocked[rec.ID]||rec.Status=="refreshing"||rec.Status=="reauth_required"{return ErrReauth}
 if rec.Status!="active"||!validToken(rec.Token){return errors.New("connection inactive")}
 if rec.AuthType!="oauth"{
  if rec.ExpiresAt!=nil&&!time.Now().Before(*rec.ExpiresAt){return ErrReauth};return nil
 }
 if rec.ExpiresAt!=nil&&time.Now().Add(60*time.Second).Before(*rec.ExpiresAt){return nil}
 if m.oauth==nil||m.oauth.config.ClientID!=rec.OAuthClientID||!validToken(rec.RefreshToken)||rec.RefreshExpiresAt==nil||!time.Now().Before(*rec.RefreshExpiresAt){return m.requireReauth(rec)}
 rec.Status="refreshing";rec.Version++
 if err:=m.save(*rec);err!=nil{return err}
 t,err:=m.oauth.exchange(ctx,url.Values{"grant_type":{"refresh_token"},"refresh_token":{rec.RefreshToken}})
 if err!=nil{return m.requireReauth(rec)}
 account,scopes,err:=m.github(t.AccessToken).VerifyIdentity(ctx)
 if err!=nil||account!=rec.AccountID{return m.requireReauth(rec)}
 rec.applyTokens(t,scopes);rec.Status="active";rec.Version++
 if err:=m.save(*rec);err!=nil{m.refreshBlocked[rec.ID]=true;return ErrReauth}
 return nil
}
