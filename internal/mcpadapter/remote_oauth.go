package mcpadapter

import(
 "context"
 "encoding/json"
 "errors"
 "mime"
 "net/http"
 "net/url"
 "strings"
 "time"
 "unicode"
 "github.com/vaibhav/pul/internal/outbound"
 "github.com/modelcontextprotocol/go-sdk/auth"
)

// RemoteOAuthConfig is operator-supplied from a private local file. The
// external authorization server, not PUL, issues and revokes OAuth tokens.
// Exactly one explicit subject/client binding per application is supported.
type RemoteOAuthConfig struct{
 Issuer string `json:"issuer"`
 IntrospectionURL string `json:"introspectionUrl"`
 ClientID string `json:"clientId"`
 ClientSecret string `json:"clientSecret"`
 Bindings map[string]OAuthBinding `json:"bindings"`
}
type OAuthBinding struct{
 Subject string `json:"subject"`
 ClientID string `json:"clientId"`
 AppToken string `json:"appToken"`
}
type oauthVerifier struct{
 config RemoteOAuthConfig
 host string
 client *http.Client
}
const oauthScope="pul:mcp"
func safeOAuthText(s string,max int)bool{
 if len(s)==0||len(s)>max{return false}
 for _,c:=range s{if unicode.IsControl(c)||unicode.IsSpace(c){return false}};return true
}
func oauthURL(raw string)(string,error){
 host,err:=outbound.Host(raw);if err!=nil{return "",err}
 u,err:=url.Parse(raw);if err!=nil||u.RawQuery!=""||u.ForceQuery||u.RawFragment!=""{return "",errors.New("invalid OAuth URL")};return host,nil
}
// ParseRemoteOAuthConfig rejects duplicate/unknown keys before configuration.
func ParseRemoteOAuthConfig(raw []byte)(*RemoteOAuthConfig,error){
 if len(raw)>64<<10{return nil,errors.New("OAuth configuration too large")}
 obj,err:=strictObject(raw);if err!=nil||!exactOAuthKeys(obj,[]string{"issuer","introspectionUrl","clientId","clientSecret","bindings"}){return nil,errors.New("invalid OAuth configuration")}
 bindings,ok:=obj["bindings"].(map[string]any);if !ok{return nil,errors.New("invalid OAuth bindings")};for _,value:=range bindings{binding,ok:=value.(map[string]any);if !ok||!exactOAuthKeys(binding,[]string{"subject","clientId","appToken"}){return nil,errors.New("invalid OAuth binding")}}
 var c RemoteOAuthConfig
 d:=json.NewDecoder(strings.NewReader(string(raw)));d.DisallowUnknownFields()
 if err:=d.Decode(&c);err!=nil{return nil,errors.New("invalid OAuth configuration")}
 return &c,nil
}
func newOAuthVerifier(c RemoteOAuthConfig,host string)(*oauthVerifier,error){
 issuerHost,err:=oauthURL(c.Issuer);if err!=nil{return nil,errors.New("invalid OAuth issuer")}
 introspectionHost,err:=oauthURL(c.IntrospectionURL)
 if err!=nil||introspectionHost!=issuerHost||!safeOAuthText(c.ClientID,256)||!safeOAuthText(c.ClientSecret,2048)||len(c.Bindings)==0||len(c.Bindings)>128{return nil,errors.New("invalid OAuth configuration")}
 copyBindings:=map[string]OAuthBinding{}
 seenTokens:=map[string]bool{}
 for app,b:=range c.Bindings{
  if !appID.MatchString(app)||!safeOAuthText(b.Subject,256)||!safeOAuthText(b.ClientID,256)||!appToken.MatchString(b.AppToken)||seenTokens[b.AppToken]{return nil,errors.New("invalid OAuth binding")}
  seenTokens[b.AppToken]=true;copyBindings[app]=b
 }
 c.Bindings=copyBindings
 return &oauthVerifier{config:c,host:host,client:outbound.Client(5*time.Second,introspectionHost)},nil
}
func(o *oauthVerifier) resource(app string)string{return "https://"+o.host+"/mcp/"+app}
func(o *oauthVerifier) metadataURL(app string)string{return "https://"+o.host+"/.well-known/oauth-protected-resource/mcp/"+app}
func(o *oauthVerifier) hasApp(app string)bool{_,ok:=o.config.Bindings[app];return ok}
func(o *oauthVerifier) metadata(w http.ResponseWriter,app string){
 w.Header().Set("Content-Type","application/json")
 w.Header().Set("Access-Control-Allow-Origin","*")
 _=json.NewEncoder(w).Encode(map[string]any{"resource":o.resource(app),"authorization_servers":[]string{o.config.Issuer},"scopes_supported":[]string{oauthScope},"bearer_methods_supported":[]string{"header"}})
}
func(o *oauthVerifier) verify(ctx context.Context,app,token string)(OAuthBinding,time.Time,error){
 denied:=auth.ErrInvalidToken
 binding,ok:=o.config.Bindings[app];if !ok||!safeOAuthText(token,8192){return OAuthBinding{},time.Time{},denied}
 form:=url.Values{"token":{token},"token_type_hint":{"access_token"}}
 req,err:=http.NewRequestWithContext(ctx,http.MethodPost,o.config.IntrospectionURL,strings.NewReader(form.Encode()));if err!=nil{return OAuthBinding{},time.Time{},denied}
 // RFC 6749 client_secret_basic form-encodes both client credentials.
 req.SetBasicAuth(url.QueryEscape(o.config.ClientID),url.QueryEscape(o.config.ClientSecret))
 req.Header.Set("Content-Type","application/x-www-form-urlencoded");req.Header.Set("Accept","application/json")
 resp,err:=o.client.Do(req);if err!=nil{return OAuthBinding{},time.Time{},denied};defer resp.Body.Close()
 media,_,err:=mime.ParseMediaType(resp.Header.Get("Content-Type"));if err!=nil||media!="application/json"||resp.StatusCode!=200{return OAuthBinding{},time.Time{},denied}
 raw,err:=outbound.ReadBounded(resp.Body,64<<10);if err!=nil{return OAuthBinding{},time.Time{},denied}
 obj,err:=strictObject(raw);if err!=nil||!rejectCaseAliases(obj,[]string{"active","iss","sub","client_id","aud","scope","exp","nbf","token_type"}){return OAuthBinding{},time.Time{},denied}
 var c struct{
  Active bool `json:"active"`
  Issuer string `json:"iss"`
  Subject string `json:"sub"`
  ClientID string `json:"client_id"`
  Audience json.RawMessage `json:"aud"`
  Scope string `json:"scope"`
  Exp int64 `json:"exp"`
  Nbf int64 `json:"nbf"`
  TokenType string `json:"token_type"`
 }
 now:=time.Now()
 if json.Unmarshal(raw,&c)!=nil||!c.Active||c.Issuer!=o.config.Issuer||c.Subject!=binding.Subject||c.ClientID!=binding.ClientID||c.Exp<=now.Unix()||c.Nbf>now.Unix()||c.TokenType!=""&&!strings.EqualFold(c.TokenType,"Bearer"){return OAuthBinding{},time.Time{},denied}
 var audiences []string;var single string
 if json.Unmarshal(c.Audience,&single)==nil{audiences=[]string{single}}else if json.Unmarshal(c.Audience,&audiences)!=nil{return OAuthBinding{},time.Time{},denied}
 // This profile deliberately rejects multi-resource bearer tokens.
 if len(audiences)!=1||audiences[0]!=o.resource(app){return OAuthBinding{},time.Time{},denied}
 allowed:=false;for _,s:=range strings.Fields(c.Scope){if s==oauthScope{allowed=true}}
 if !allowed{return OAuthBinding{},time.Time{},denied}
 return binding,time.Unix(c.Exp,0),nil
}

func exactOAuthKeys(obj map[string]any,keys []string)bool{
 if len(obj)!=len(keys){return false};for _,k:=range keys{if _,ok:=obj[k];!ok{return false}};return true
}
func rejectCaseAliases(obj map[string]any,keys []string)bool{
 for actual:=range obj{for _,key:=range keys{if actual!=key&&strings.EqualFold(actual,key){return false}}};return true
}
