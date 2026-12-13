package main

import(
 "crypto/tls"
 "crypto/x509"
 "errors"
 "net"
 "net/url"
 "sync"
 "sync/atomic"
 "time"
)

// Certificate refresh is operator-managed: no ACME client or private-key
// network transmission. A malformed renewal cannot replace a valid pair.
type remoteCertificate struct{certPath,keyPath,hostname string;pair atomic.Pointer[tls.Certificate]}
func newRemoteCertificate(cert,key,authority string)(*remoteCertificate,error){
 u,err:=url.Parse("https://"+authority);if err!=nil||u.Host!=authority||u.Hostname()==""{return nil,errors.New("invalid certificate host")}
 c:=&remoteCertificate{certPath:cert,keyPath:key,hostname:u.Hostname()}
 if err=c.reload();err!=nil{return nil,err};return c,nil
}
func(c *remoteCertificate) reload()error{
 cert,err:=readRemoteRegularFile(c.certPath,1<<20,false);if err!=nil{return err}
 key,err:=readRemotePrivateFile(c.keyPath,128<<10);if err!=nil{return err}
 defer clear(key)
 pair,err:=tls.X509KeyPair(cert,key);if err!=nil||len(pair.Certificate)==0{return errors.New("invalid TLS pair")}
 leaf,err:=x509.ParseCertificate(pair.Certificate[0]);if err!=nil{return errors.New("invalid TLS certificate")}
 now:=time.Now()
 if leaf.VerifyHostname(c.hostname)!=nil||now.Before(leaf.NotBefore)||!now.Before(leaf.NotAfter){return errors.New("TLS certificate host or validity rejected")}
 if len(leaf.ExtKeyUsage)>0{allowed:=false;for _,usage:=range leaf.ExtKeyUsage{if usage==x509.ExtKeyUsageServerAuth||usage==x509.ExtKeyUsageAny{allowed=true}};if !allowed{return errors.New("TLS server authentication usage required")}}
 pair.Leaf=leaf;c.pair.Store(&pair);return nil
}
func(c *remoteCertificate) get(_ *tls.ClientHelloInfo)(*tls.Certificate,error){
 pair:=c.pair.Load();now:=time.Now()
 if pair==nil||pair.Leaf==nil||now.Before(pair.Leaf.NotBefore)||!now.Before(pair.Leaf.NotAfter){return nil,errors.New("no valid TLS certificate")}
 return pair,nil
}

// Limit accepted TCP sockets before TLS handshake and HTTP admission.
// Kernel backlog, distributed DoS and firewall limits remain external.
type remoteListener struct{net.Listener;slots chan struct{};done chan struct{};once sync.Once}
type remoteConn struct{net.Conn;release func();once sync.Once}
func newRemoteListener(l net.Listener,limit int)*remoteListener{return &remoteListener{Listener:l,slots:make(chan struct{},limit),done:make(chan struct{})}}
func(l *remoteListener) Accept()(net.Conn,error){
 select{case <-l.done:return nil,net.ErrClosed;case l.slots<-struct{}{}:}
 c,err:=l.Listener.Accept();if err!=nil{<-l.slots;return nil,err}
 return &remoteConn{Conn:c,release:func(){<-l.slots}},nil
}
func(l *remoteListener) Close()error{l.once.Do(func(){close(l.done)});return l.Listener.Close()}
func(c *remoteConn) Close()error{err:=c.Conn.Close();c.once.Do(c.release);return err}
