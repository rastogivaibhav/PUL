// Package outbound implements the production connector HTTP boundary.
// Native code and operator configuration are trusted; requests and DNS are not.
package outbound

import (
 "context"
 "crypto/tls"
 "errors"
 "io"
 "net"
 "net/http"
 "net/netip"
 "net/url"
 "regexp"
 "strings"
 "time"
)

const MaxRequestBytes=1<<20
var alpha=regexp.MustCompile("[a-z]")
var hostLabel=regexp.MustCompile("^[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$")
func Host(raw string)(string,error){
 if len(raw)>8192{return "",errors.New("destination too long")}
 u,err:=url.Parse(raw)
 if err!=nil||u.Scheme!="https"||u.User!=nil||u.Opaque!=""||u.Fragment!=""||u.RawFragment!=""||strings.Contains(raw,"#")||u.Host==""{return "",errors.New("invalid HTTPS destination")}
 host:=u.Hostname()
 if host==""||len(host)>253||strings.HasSuffix(host,".")||strings.Contains(host,"%")||net.ParseIP(host)!=nil||u.Port()!=""&&u.Port()!="443"{return "",errors.New("invalid destination host or port")}
 if u.Host!=host&&u.Host!=host+":443"{return "",errors.New("invalid destination authority")}
 labels:=strings.Split(host,".");if len(labels)<2{return "",errors.New("fully qualified DNS host required")}
 for _,label:=range labels{if !hostLabel.MatchString(label){return "",errors.New("invalid DNS hostname")}}
 // Avoid ambiguous numeric hostname spellings and local DNS suffixes.
 last:=strings.ToLower(labels[len(labels)-1]);if last=="local"||last=="localhost"||last=="internal"||last=="home"||last=="lan"||last=="arpa"||last=="test"{return "",errors.New("local destination prohibited")}
 if !alpha.MatchString(last){return "",errors.New("numeric hostname prohibited")}
 return strings.ToLower(host),nil
}
func Allowed(raw string,hosts []string)error{
 host,err:=Host(raw);if err!=nil{return err}
 for _,allowed:=range hosts{if strings.EqualFold(strings.TrimSpace(allowed),host){return nil}}
 return errors.New("destination not explicitly allowed")
}
var blocked=[]netip.Prefix{
 netip.MustParsePrefix("0.0.0.0/8"),netip.MustParsePrefix("10.0.0.0/8"),netip.MustParsePrefix("100.64.0.0/10"),netip.MustParsePrefix("127.0.0.0/8"),netip.MustParsePrefix("169.254.0.0/16"),netip.MustParsePrefix("172.16.0.0/12"),netip.MustParsePrefix("192.0.0.0/24"),netip.MustParsePrefix("192.0.2.0/24"),netip.MustParsePrefix("192.88.99.0/24"),netip.MustParsePrefix("192.168.0.0/16"),netip.MustParsePrefix("198.18.0.0/15"),netip.MustParsePrefix("198.51.100.0/24"),netip.MustParsePrefix("203.0.113.0/24"),netip.MustParsePrefix("224.0.0.0/4"),netip.MustParsePrefix("240.0.0.0/4"),
 netip.MustParsePrefix("2001::/23"),netip.MustParsePrefix("2001:db8::/32"),netip.MustParsePrefix("2002::/16"),netip.MustParsePrefix("3fff::/20"),
}
var globalV6=netip.MustParsePrefix("2000::/3")
func publicIP(ip netip.Addr)bool{
 ip=ip.Unmap()
 if !ip.IsValid()||ip.Zone()!=""||!ip.IsGlobalUnicast()||ip.IsPrivate()||ip.IsLoopback()||ip.IsLinkLocalUnicast()||ip.IsMulticast(){return false}
 if ip.Is6()&&!globalV6.Contains(ip){return false}
 for _,p:=range blocked{if p.Contains(ip){return false}}
 return true
}
type lookupFunc func(context.Context,string,string)([]netip.Addr,error)
type dialFunc func(context.Context,string,string)(net.Conn,error)
func pinnedDial(hosts []string,lookup lookupFunc,dial dialFunc)dialFunc{
 return func(ctx context.Context,network,address string)(net.Conn,error){
  host,port,err:=net.SplitHostPort(address)
  if err!=nil||port!="443"||Allowed("https://"+host,hosts)!=nil{return nil,errors.New("outbound dial denied")}
  ips,err:=lookup(ctx,"ip",host)
  if err!=nil||len(ips)==0||len(ips)>32{return nil,errors.New("destination DNS resolution failed")}
  // Reject mixed public/private answers before any connection. Dial the exact
  // checked numeric address, not the hostname, preventing a second lookup.
  for _,ip:=range ips{if !publicIP(ip){return nil,errors.New("destination resolved to prohibited IP")}}
  for _,ip:=range ips{conn,err:=dial(ctx,network,net.JoinHostPort(ip.Unmap().String(),port));if err==nil{return conn,nil};if ctx.Err()!=nil{break}}
  return nil,errors.New("outbound connection failed")
 }
}
type guardedTransport struct{hosts []string; transport *http.Transport}
func(t guardedTransport)RoundTrip(r *http.Request)(*http.Response,error){
 if err:=Allowed(r.URL.String(),t.hosts);err!=nil{return nil,err}
 if r.Host!=""&&r.Host!=r.URL.Host{return nil,errors.New("host override forbidden")}
 if r.Body!=nil&&r.Body!=http.NoBody&&(r.ContentLength<=0||r.ContentLength>MaxRequestBytes){return nil,errors.New("unbounded outbound request body")}
 return t.transport.RoundTrip(r)
}
func Client(timeout time.Duration,hosts ...string)*http.Client{
 allowed:=append([]string(nil),hosts...)
 d:=&net.Dialer{Timeout:5*time.Second}
 tr:=&http.Transport{Proxy:nil,DialContext:pinnedDial(allowed,net.DefaultResolver.LookupNetIP,d.DialContext),TLSClientConfig:&tls.Config{MinVersion:tls.VersionTLS12},TLSHandshakeTimeout:5*time.Second,ResponseHeaderTimeout:10*time.Second,MaxResponseHeaderBytes:64<<10,DisableKeepAlives:true,ForceAttemptHTTP2:false}
 return &http.Client{Timeout:timeout,Transport:guardedTransport{allowed,tr},CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
}
func ReadBounded(r io.Reader,max int64)([]byte,error){
 b,err:=io.ReadAll(io.LimitReader(r,max+1));if err!=nil{return nil,errors.New("provider response read failed")};if int64(len(b))>max{return nil,errors.New("provider response exceeds limit")};return b,nil
}
// Only benign, explicitly named caller headers are allowed. Credential and
// routing headers belong to the trusted connector, not the requesting agent.
func ApplyHeaders(r *http.Request,headers map[string]any)error{
 if len(headers)>16{return errors.New("too many request headers")}
 seen:=map[string]bool{}
 for name,value:=range headers{
  key:=strings.ToLower(name);if seen[key]{return errors.New("duplicate header")};seen[key]=true
  switch key{case "accept","content-type","if-none-match","if-modified-since":default:return errors.New("caller header not allowed")}
  v,ok:=value.(string);if !ok||len(v)>4096{return errors.New("invalid header value")}
  for _,ch:=range v{if ch<32||ch==127{return errors.New("invalid header value")}}
  r.Header.Set(name,v)
 };return nil
}
