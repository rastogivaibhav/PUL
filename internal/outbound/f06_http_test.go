package outbound

import(
 "context"
 "errors"
 "io"
 "net"
 "net/http"
 "net/netip"
 "strings"
 "testing"
 "time"
)

func TestF06T02RejectPrivateAndPinDNS(t *testing.T){
 ctx:=context.Background()
 for _,raw:=range []string{"127.0.0.1","10.0.0.1","172.16.0.1","192.168.0.1","169.254.169.254","100.64.0.1","0.0.0.0","224.0.0.1","::1","fc00::1","fe80::1","::ffff:127.0.0.1","64:ff9b::a00:1","2002:7f00:1::1","2001:db8::1"}{
  if publicIP(netip.MustParseAddr(raw)){t.Errorf("prohibited IP accepted %s",raw)}
  count:=0
  lookup:=func(context.Context,string,string)([]netip.Addr,error){return []netip.Addr{netip.MustParseAddr("8.8.8.8"),netip.MustParseAddr(raw)},nil}
  dial:=func(context.Context,string,string)(net.Conn,error){count++;return nil,errors.New("fixture")}
  if _,err:=pinnedDial([]string{"api.example.com"},lookup,dial)(ctx,"tcp","api.example.com:443");err==nil||count!=0{t.Fatal("mixed DNS answer was dialed")}
 }
 // Resolver changes on the second call. No second hostname lookup may occur
 // inside a dial; a subsequent request must recheck the new private answer.
 lookups,dials:=0,0
 lookup:=func(_ context.Context,network,host string)([]netip.Addr,error){lookups++;if host!="api.example.com"{t.Fatal("unexpected hostname")};if lookups==1{return []netip.Addr{netip.MustParseAddr("8.8.8.8")},nil};return []netip.Addr{netip.MustParseAddr("127.0.0.1")},nil}
 dial:=func(_ context.Context,network,address string)(net.Conn,error){dials++;if address!="8.8.8.8:443"{t.Fatal("dial not pinned to checked IP")};return nil,errors.New("fixture")}
 guarded:=pinnedDial([]string{"api.example.com"},lookup,dial)
 guarded(ctx,"tcp","api.example.com:443");guarded(ctx,"tcp","api.example.com:443");guarded(ctx,"tcp","other.example.com:443")
 if lookups!=2||dials!=1{t.Fatalf("lookups=%d dials=%d",lookups,dials)}
 if !publicIP(netip.MustParseAddr("2606:4700:4700::1111")){t.Fatal("global IPv6 rejected")}
}
type fixtureRoundTrip func(*http.Request)(*http.Response,error)
func(f fixtureRoundTrip)RoundTrip(r *http.Request)(*http.Response,error){return f(r)}
func TestF06T02RedirectProxyAndPort(t *testing.T){
 t.Setenv("HTTPS_PROXY","http://127.0.0.1:9999")
 c:=Client(time.Second,"api.example.com")
 tr:=c.Transport.(guardedTransport)
 if tr.transport.Proxy!=nil||!tr.transport.DisableKeepAlives{t.Fatal("ambient proxy or implicit retries enabled")}
 for _,raw:=range []string{"http://api.example.com","https://api.example.com:444","https://api.example.com.evil.org","https://api.example.com@evil.org","https://api.example.com./","https://127.0.0.1","https://[::1]","https://api.example.com/#x","https://api.example.com:","https://api%2eexample.com"}{
  if Allowed(raw,[]string{"api.example.com"})==nil{t.Errorf("unsafe destination accepted: %s",raw)}
 }
 count:=0
 c.Transport=fixtureRoundTrip(func(r *http.Request)(*http.Response,error){count++;return &http.Response{StatusCode:307,Header:http.Header{"Location":{"https://other.example.com/"}},Body:io.NopCloser(strings.NewReader("")),Request:r},nil})
 response,err:=c.Get("https://api.example.com")
 if err!=nil||response.StatusCode!=307||count!=1{t.Fatal("redirect followed")};response.Body.Close()
}
func TestF06T03HeaderAndResponseLimits(t *testing.T){
 for _,headers:=range []map[string]any{{"Authorization":"fixture"},{"Cookie":"fixture"},{"X-Api-Key":"fixture"},{"Host":"other.example.com"},{"Accept":"application/json\r\nX-Test: bad"},{"Accept":true},{"accept":"a","Accept":"b"}}{
  r,_:=http.NewRequest("GET","https://api.example.com",nil);if ApplyHeaders(r,headers)==nil{t.Fatal("unsafe header accepted")}
 }
 r,_:=http.NewRequest("GET","https://api.example.com",nil);if err:=ApplyHeaders(r,map[string]any{"Accept":"application/json"});err!=nil{t.Fatal(err)}
 if _,err:=ReadBounded(strings.NewReader("12345"),4);err==nil{t.Fatal("truncated response accepted")}
 if b,err:=ReadBounded(strings.NewReader("1234"),4);err!=nil||string(b)!="1234"{t.Fatal("valid bounded response rejected")}
}
