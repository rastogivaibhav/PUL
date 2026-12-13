package recording

import(
 "context"
 "crypto/sha256"
 "encoding/hex"
 "errors"
 "mime"
 "net/http"
 "net/url"
 "time"
 "github.com/vaibhav/pul/internal/outbound"
)
type UpstreamDrift struct {
 Drift
 ObservedDigest string `json:"observedDigest"`
}

// CheckUpstream compares an operator-selected public JSON schema URL. It never
// uses provider credentials, redirects, automatic discovery or external refs.
func CheckUpstream(ctx context.Context,baseline []byte,endpoint string,allowedHosts []string)(UpstreamDrift,error){
 return checkUpstream(ctx,baseline,endpoint,allowedHosts,outbound.Client(15*time.Second,allowedHosts...))
}
func checkUpstream(ctx context.Context,baseline []byte,endpoint string,allowedHosts []string,client *http.Client)(UpstreamDrift,error){
 var result UpstreamDrift
 if _,err:=CompareSchemas(baseline,baseline);err!=nil{return result,ErrInvalid}
 u,err:=url.Parse(endpoint);if err!=nil||u.RawQuery!=""||u.ForceQuery||outbound.Allowed(endpoint,allowedHosts)!=nil{return result,errors.New("schema destination denied")}
 req,err:=http.NewRequestWithContext(ctx,http.MethodGet,endpoint,nil);if err!=nil{return result,ErrInvalid}
 req.Header.Set("Accept","application/schema+json, application/json")
 resp,err:=client.Do(req);if err!=nil{return result,errors.New("schema fetch failed")};defer resp.Body.Close()
 if resp.StatusCode!=http.StatusOK{return result,errors.New("schema fetch rejected")}
 kind,_,err:=mime.ParseMediaType(resp.Header.Get("Content-Type"));if err!=nil||(kind!="application/json"&&kind!="application/schema+json"){return result,ErrInvalid}
 raw,err:=outbound.ReadBounded(resp.Body,1<<20);if err!=nil{return result,ErrInvalid}
 result.Drift,err=CompareSchemas(baseline,raw);if err!=nil{return UpstreamDrift{},err}
 digest:=sha256.Sum256(raw);result.ObservedDigest="sha256:"+hex.EncodeToString(digest[:]);return result,nil
}
