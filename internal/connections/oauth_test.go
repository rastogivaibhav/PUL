package connections

import (
 "context"
 "crypto/sha256"
 "encoding/base64"
 "encoding/json"
 "errors"
 "net/http"
 "net/http/httptest"
 "net/url"
 "os"
 "path/filepath"
 "strings"
 "sync"
 "sync/atomic"
 "testing"
 "time"

 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/secret"
)
type oauthFixture struct{token string}
func(*oauthFixture)Provider()string{return "github"}
func(*oauthFixture)Operations()[]model.Operation{return []model.Operation{{Name:"repo.github.search_code",Provider:"github"}}}
func(*oauthFixture)Health(context.Context)error{return nil}
func(f *oauthFixture)VerifyIdentity(context.Context)(string,[]string,error){if !strings.HasPrefix(f.token,"fixture-"){return "",nil,errors.New("bad fixture")};return "42",[]string{"repo"},nil}
func(f *oauthFixture)Execute(context.Context,model.ExecutionRequest)(map[string]any,error){return map[string]any{"fixture":true},nil}

func oauthManager(t *testing.T)(*Manager,*secret.EncryptedFileStore){
 t.Helper();t.Setenv("PUL_SECRET_KEY","");st,err:=secret.NewEncryptedFileStore(filepath.Join(t.TempDir(),"secrets.json"));if err!=nil{t.Fatal(err)}
 m:=New(st,func(s string)ScopedConnector{return &oauthFixture{token:s}})
 if err:=m.ConfigureGitHubOAuth(OAuthConfig{ClientID:"fixture-client",ClientSecret:"fixture-client-secret",RedirectURI:"http://127.0.0.1:8080/v1/oauth/github/callback"});err!=nil{t.Fatal(err)};return m,st
}
func oauthSpec()Connection{return Connection{ID:"github:work",Provider:"github",AppID:"a",Environment:"local",Operations:[]string{"repo.github.search_code"}}}
func fixtureTokens(w http.ResponseWriter,access,refresh string){w.Header().Set("Content-Type","application/json");json.NewEncoder(w).Encode(tokenResponse{AccessToken:access,RefreshToken:refresh,TokenType:"bearer",ExpiresIn:3600,RefreshExpiresIn:7200,Scope:"repo"})}
func TestF04T04OAuthStateRedirectAndPKCE(t *testing.T){
 m,st:=oauthManager(t);var calls atomic.Int32;var challenge string
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  calls.Add(1);r.ParseForm();v:=sha256.Sum256([]byte(r.Form.Get("code_verifier")))
  if base64.RawURLEncoding.EncodeToString(v[:])!=challenge||r.Form.Get("redirect_uri")!=m.oauth.config.RedirectURI||r.Form.Get("client_secret")!="fixture-client-secret"||r.Form.Get("code")!="fixture-code"{t.Error("incorrect exchange binding")}
  fixtureTokens(w,"fixture-access","fixture-refresh")
 }));defer srv.Close();m.oauth.tokenURL=srv.URL;m.oauth.http=srv.Client()
 start,err:=m.BeginOAuth(oauthSpec());if err!=nil{t.Fatal(err)}
 u,_:=url.Parse(start.AuthorizationURL);q:=u.Query();state:=q.Get("state");challenge=q.Get("code_challenge")
 if u.Host!="github.com"||state==""||challenge==""||q.Get("code_challenge_method")!="S256"||strings.Contains(start.AuthorizationURL,"fixture-client-secret"){t.Fatal("unsafe authorization URL")}
 callback:=m.oauth.config.RedirectURI+"?code=fixture-code&state="+url.QueryEscape(state)
 allow:=func(Connection)bool{return true}
 for _,bad:=range []string{strings.Replace(callback,"127.0.0.1","localhost",1),strings.Replace(callback,":8080",":8081",1),m.oauth.config.RedirectURI+"?code=fixture-code&state=wrong",callback+"&state=duplicate"}{
  if _,err:=m.FinishOAuth(context.Background(),bad,allow);err==nil{t.Fatal("invalid callback accepted")}
 }
 if calls.Load()!=0{t.Fatal("invalid state caused exchange")}
 c,err:=m.FinishOAuth(context.Background(),callback,allow);if err!=nil||c.AuthType!="oauth"||c.AccountID!="42"{t.Fatalf("valid callback failed: %v",err)}
 if _,err:=m.FinishOAuth(context.Background(),callback,allow);err==nil||calls.Load()!=1{t.Fatal("callback replay")}
 list,_:=m.List();raw,_:=json.Marshal(list);for _,s:=range []string{"fixture-access","fixture-refresh","fixture-client-secret","fixture-code",state}{if strings.Contains(string(raw),s){t.Fatal("secret in metadata")}}
 // Only encrypted storage is used; the secret interface returns plaintext to trusted runtime.
 keys,err:=st.List("connection/");if err!=nil||len(keys)!=1{t.Fatal("credential record missing")}
}
func TestF04T03RefreshRaceAndInvalidGrant(t *testing.T){
 m,_:=oauthManager(t);var calls atomic.Int32;var reject atomic.Bool
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  calls.Add(1);r.ParseForm();if r.Form.Get("grant_type")!="refresh_token"{t.Error("wrong grant")}
  if reject.Load(){w.Write([]byte(`{"error":"invalid_grant","error_description":"fixture-secret-must-not-leak"}`));return}
  if r.Form.Get("refresh_token")!="fixture-old-refresh"{t.Error("wrong refresh token")}
  fixtureTokens(w,"fixture-new-access","fixture-new-refresh")
 }));defer srv.Close();m.oauth.tokenURL=srv.URL;m.oauth.http=srv.Client()
 past:=time.Now().Add(-time.Minute);future:=time.Now().Add(time.Hour);spec:=oauthSpec();spec.AuthType="oauth";spec.AccountID="42";spec.CredentialRef=key(spec.ID);spec.Status="active";spec.ExpiresAt=&past;spec.Version=1
 rec:=record{Connection:spec,Token:"fixture-old-access",RefreshToken:"fixture-old-refresh",RefreshExpiresAt:&future,OAuthClientID:"fixture-client"};if err:=m.save(rec);err!=nil{t.Fatal(err)}
 app:=model.App{ID:"a",Status:"active",Environment:"local"};op:=model.Operation{Name:"repo.github.search_code",Provider:"github"}
 var wg sync.WaitGroup
 for i:=0;i<32;i++{wg.Add(1);go func(){defer wg.Done();c,err:=m.ResolveContext(context.Background(),spec.ID,app,op);if err!=nil{t.Error(err);return};if c.(*oauthFixture).token!="fixture-new-access"{t.Error("stale token")}}()};wg.Wait()
 if calls.Load()!=1{t.Fatalf("refresh count %d",calls.Load())}
 rec,err:=m.load(spec.ID);if err!=nil||rec.RefreshToken!="fixture-new-refresh"{t.Fatal("rotated token not persisted")}
 rec.ExpiresAt=&past;if err=m.save(rec);err!=nil{t.Fatal(err)};reject.Store(true)
 for i:=0;i<3;i++{_,err=m.ResolveContext(context.Background(),spec.ID,app,op);if !errors.Is(err,ErrReauth)||strings.Contains(err.Error(),"fixture-secret"){t.Fatal("invalid grant not surfaced safely")}}
 if calls.Load()!=2{t.Fatal("invalid grant retried")}
 rec,err=m.load(spec.ID);if err!=nil||rec.Status!="reauth_required"||rec.Token!=""||rec.RefreshToken!=""{t.Fatal("invalid credentials retained")}
}
func TestF04RefreshIntentAndReauth(t *testing.T){
 m,_:=oauthManager(t);spec:=oauthSpec();spec.AuthType="oauth";spec.CredentialRef=key(spec.ID);spec.AccountID="42";spec.Status="refreshing";spec.Version=3
 if err:=m.save(record{Connection:spec,Token:"fixture-old",RefreshToken:"fixture-consumed",OAuthClientID:"fixture-client"});err!=nil{t.Fatal(err)}
 if _,err:=m.Test(context.Background(),spec.ID);!errors.Is(err,ErrReauth){t.Fatal("interrupted refresh not fail closed")}
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){fixtureTokens(w,"fixture-reauthed","fixture-reauthed-refresh")}));defer srv.Close();m.oauth.tokenURL=srv.URL;m.oauth.http=srv.Client()
 start,err:=m.BeginOAuth(oauthSpec());if err!=nil{t.Fatal(err)};u,_:=url.Parse(start.AuthorizationURL)
 c,err:=m.FinishOAuth(context.Background(),m.oauth.config.RedirectURI+"?code=fixture-code&state="+u.Query().Get("state"),func(Connection)bool{return true})
 if err!=nil||c.Version!=4||c.Status!="active"{t.Fatalf("reauth failed %v",err)}
}

func TestF04RefreshDoesNotBlockUnrelatedConnection(t *testing.T){
 m,_:=oauthManager(t)
 // Find another ID with a distinct lock stripe (fixed test uses deterministic names).
 first:=oauthSpec();second:=first;second.ID="github:personal"
 entered:=make(chan struct{});release:=make(chan struct{})
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){close(entered);<-release;fixtureTokens(w,"fixture-fresh","fixture-refresh-new")}));defer srv.Close();m.oauth.tokenURL=srv.URL;m.oauth.http=srv.Client()
 past:=time.Now().Add(-time.Minute);future:=time.Now().Add(time.Hour)
 for _,spec:=range []Connection{first,second}{
  spec.AuthType="oauth";spec.CredentialRef=key(spec.ID);spec.AccountID="42";spec.Status="active";spec.Version=1;spec.ExpiresAt=&future
  if spec.ID==first.ID{spec.ExpiresAt=&past}
  if err:=m.save(record{Connection:spec,Token:"fixture-access",RefreshToken:"fixture-refresh",RefreshExpiresAt:&future,OAuthClientID:"fixture-client"});err!=nil{t.Fatal(err)}
 }
 app:=model.App{ID:"a",Status:"active",Environment:"local"};op:=model.Operation{Name:"repo.github.search_code",Provider:"github"}
 done:=make(chan error,1);go func(){_,err:=m.Resolve(first.ID,app,op);done<-err}()
 select{case <-entered:case <-time.After(3*time.Second):t.Fatal("refresh did not enter")}
 other:=make(chan error,1);go func(){_,err:=m.Revoke(second.ID);other<-err}()
 select{case err:=<-other:if err!=nil{close(release);t.Fatal(err)};case <-time.After(2*time.Second):close(release);t.Fatal("unrelated connection blocked")}
 close(release);if err:=<-done;err!=nil{t.Fatal(err)}
}
func TestF04OAuthExpiredAndRevokedAuthorization(t *testing.T){
 m,_:=oauthManager(t);var calls atomic.Int32
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){calls.Add(1);fixtureTokens(w,"fixture-access","fixture-refresh")}));defer srv.Close();m.oauth.tokenURL=srv.URL;m.oauth.http=srv.Client()
 start,err:=m.BeginOAuth(oauthSpec());if err!=nil{t.Fatal(err)};u,_:=url.Parse(start.AuthorizationURL);state:=u.Query().Get("state")
 p:=m.pending[state];p.expires=time.Now().Add(-time.Minute);m.pending[state]=p
 if _,err:=m.FinishOAuth(context.Background(),m.oauth.config.RedirectURI+"?code=fixture-code&state="+state,func(Connection)bool{return true});err==nil{t.Fatal("expired state accepted")}
 start,err=m.BeginOAuth(oauthSpec());if err!=nil{t.Fatal(err)};u,_=url.Parse(start.AuthorizationURL)
 if _,err:=m.FinishOAuth(context.Background(),m.oauth.config.RedirectURI+"?code=fixture-code&state="+u.Query().Get("state"),func(Connection)bool{return false});err==nil{t.Fatal("revoked app accepted")}
 if calls.Load()!=0{t.Fatal("invalid authorization exchanged")}
}
func TestF04OAuthRefreshIntentSurvivesReopen(t *testing.T){
 dir:=t.TempDir();path:=filepath.Join(dir,"vault.json");t.Setenv("PUL_SECRET_KEY","")
 st,err:=secret.NewEncryptedFileStore(path);if err!=nil{t.Fatal(err)}
 m:=New(st,func(s string)ScopedConnector{return &oauthFixture{token:s}})
 spec:=oauthSpec();spec.Status="refreshing";spec.AuthType="oauth";spec.CredentialRef=key(spec.ID);spec.AccountID="42"
 if err:=m.save(record{Connection:spec,Token:"fixture-old-secret",RefreshToken:"fixture-consumed-refresh"});err!=nil{t.Fatal(err)}
 raw,err:=os.ReadFile(path);if err!=nil||strings.Contains(string(raw),"fixture-old-secret")||strings.Contains(string(raw),"fixture-consumed-refresh"){t.Fatal("vault contains plaintext or missing")}
 reopened,err:=secret.NewEncryptedFileStore(path);if err!=nil{t.Fatal(err)}
 m=New(reopened,func(s string)ScopedConnector{return &oauthFixture{token:s}})
 if _,err:=m.Test(context.Background(),spec.ID);!errors.Is(err,ErrReauth){t.Fatal("restart permitted unsafe refresh reuse")}
}
