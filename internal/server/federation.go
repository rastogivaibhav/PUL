package server
import(
 "errors"
 "net"
 "net/http"
 "github.com/vaibhav/pul/internal/federation"
)
func(s *Server)EnableFederation(n *federation.Node){s.federation=n}
func(s *Server)federationControl(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store")
 host,_,e:=net.SplitHostPort(r.RemoteAddr);ip:=net.ParseIP(host)
 if ok,_:=s.authorizeAdmin(r);!ok||e!=nil||ip==nil||!ip.IsLoopback()||r.Header.Get("Origin")!=""{
  write(w,401,map[string]string{"error":"local operator authorization required"});return
 }
 if r.URL.RawQuery!=""{write(w,400,map[string]string{"error":"invalid federation request"});return}
 if r.Method=="GET"{profile:="discovery-only-v1";if s.federationExecution{profile="governed-execution-v1"};write(w,200,map[string]string{"id":s.federation.ID(),"profile":profile});return}
 id,action:=r.PathValue("id"),r.PathValue("action")
 if !federation.ValidID(id)||action!="discover"&&action!="revoke"{write(w,404,map[string]string{"error":"unknown federation action"});return}
 var body map[string]any
 if !decodeRequest(w,r,&body){return}
 if body==nil||len(body)!=0{write(w,400,map[string]string{"error":"empty object required"});return}
 switch action{
 case "discover":
  caps,e:=s.federation.Discover(r.Context(),id);if e!=nil{write(w,503,map[string]string{"error":"trusted peer discovery unavailable"});return}
  write(w,200,map[string]any{"peer":id,"status":"authenticated_discovery","capabilities":caps,"executionAuthorized":false})
 case "revoke":
  s.appMutation.Lock();defer s.appMutation.Unlock()
  e:=s.federation.RevokePeer(id)
  if errors.Is(e,federation.ErrRevocationPersistence){write(w,503,map[string]string{"error":"peer blocked in memory; durable revoke failed; remove from config before restart"});return}
  if e!=nil{write(w,409,map[string]string{"error":"peer unavailable"});return}
  write(w,200,map[string]string{"status":"revoked","peer":id})
 }
}
