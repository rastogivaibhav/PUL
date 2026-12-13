package main
import(
 "crypto/ecdsa"
 "crypto/elliptic"
 "crypto/rand"
 "crypto/x509"
 "crypto/x509/pkix"
 "encoding/pem"
 "math/big"
 "net"
 "os"
 "path/filepath"
 "testing"
 "time"
)
func f18CertFixture(t *testing.T,dir,host string,serial int64,from,until time.Time)(string,string){
 t.Helper()
 key,err:=ecdsa.GenerateKey(elliptic.P256(),rand.Reader);if err!=nil{t.Fatal(err)}
 tmpl:=&x509.Certificate{SerialNumber:big.NewInt(serial),Subject:pkix.Name{CommonName:host},DNSNames:[]string{host},NotBefore:from,NotAfter:until,KeyUsage:x509.KeyUsageDigitalSignature,ExtKeyUsage:[]x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
 cert,err:=x509.CreateCertificate(rand.Reader,tmpl,tmpl,&key.PublicKey,key);if err!=nil{t.Fatal(err)}
 raw,err:=x509.MarshalPKCS8PrivateKey(key);if err!=nil{t.Fatal(err)}
 cp,kp:=filepath.Join(dir,"server.pem"),filepath.Join(dir,"server.key")
 if err=os.WriteFile(cp,pem.EncodeToMemory(&pem.Block{Type:"CERTIFICATE",Bytes:cert}),0600);err!=nil{t.Fatal(err)}
 if err=os.WriteFile(kp,pem.EncodeToMemory(&pem.Block{Type:"PRIVATE KEY",Bytes:raw}),0600);err!=nil{t.Fatal(err)}
 return cp,kp
}
func TestF18TLSCertificateLifecycle(t *testing.T){
 dir:=t.TempDir();now:=time.Now()
 cp,kp:=f18CertFixture(t,dir,"mcp.example.com",1,now.Add(-time.Minute),now.Add(time.Hour))
 c,err:=newRemoteCertificate(cp,kp,"mcp.example.com:8443");if err!=nil{t.Fatal(err)}
 if first,e:=c.get(nil);e!=nil||first.Leaf.SerialNumber.Int64()!=1{t.Fatal("valid certificate not available")}
 f18CertFixture(t,dir,"mcp.example.com",2,now.Add(-time.Minute),now.Add(time.Hour))
 if err=c.reload();err!=nil{t.Fatal(err)}
 if second,e:=c.get(nil);e!=nil||second.Leaf.SerialNumber.Int64()!=2{t.Fatal("renewal not loaded")}
 f18CertFixture(t,dir,"wrong.example.com",3,now.Add(-time.Minute),now.Add(time.Hour))
 if err=c.reload();err==nil{t.Fatal("hostname mismatch accepted")}
 if old,e:=c.get(nil);e!=nil||old.Leaf.SerialNumber.Int64()!=2{t.Fatal("valid last certificate not retained")}
 f18CertFixture(t,dir,"mcp.example.com",4,now.Add(-time.Hour),now.Add(-time.Minute))
 if _,err=newRemoteCertificate(cp,kp,"mcp.example.com");err==nil{t.Fatal("expired certificate accepted")}
}
func TestF18TLSConnectionAdmission(t *testing.T){
 raw,err:=net.Listen("tcp","127.0.0.1:0");if err!=nil{t.Fatal(err)}
 l:=newRemoteListener(raw,1);defer l.Close()
 clients:=make(chan net.Conn,2);fail:=make(chan error,2)
 go func(){for i:=0;i<2;i++{c,e:=l.Accept();if e!=nil{fail<-e;return};clients<-c}}()
 a,err:=net.Dial("tcp",raw.Addr().String());if err!=nil{t.Fatal(err)};defer a.Close()
 var first net.Conn;select{case first=<-clients:case e:=<-fail:t.Fatal(e);case <-time.After(time.Second):t.Fatal("accept blocked")}
 b,err:=net.Dial("tcp",raw.Addr().String());if err!=nil{t.Fatal(err)};defer b.Close()
 select{case c:=<-clients:c.Close();t.Fatal("connection cap bypassed");case <-time.After(50*time.Millisecond):}
 first.Close()
 select{case c:=<-clients:c.Close();case e:=<-fail:t.Fatal(e);case <-time.After(time.Second):t.Fatal("connection quota not released")}
}
