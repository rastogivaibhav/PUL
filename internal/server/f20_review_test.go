package server
import(
 "context"
 "encoding/json"
 "crypto/ed25519"
 "crypto/rand"
 "testing"
 "github.com/vaibhav/pul/internal/connections"
 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/signedevidence"
)
type f20ScopedFixture struct{*f05Connector;op model.Operation}
func(c *f20ScopedFixture)Operations()[]model.Operation{return []model.Operation{c.op}}
func TestF20ReviewedConnectionGovernance(t *testing.T){
 h:=f05Setup(t,true)
 digest:=model.Digest("review-fixture")
 op:=model.Operation{Name:"api.fixture.getitem",Provider:"fixture",Domain:"api",Verb:"getitem",Risk:model.RiskRead,ApprovalDefault:model.ApprovalRequired,ExecutionMode:"native",Version:"legacy-v1",ReviewDigest:digest,InputSchema:map[string]any{"type":"object","properties":map[string]any{},"required":[]string{},"additionalProperties":false}}
 factory:=func(token string)connections.ScopedConnector{return &f20ScopedFixture{&f05Connector{calls:&h.calls,provider:"fixture"},op}}
 if e:=h.broker.RegisterReviewedProvider("fixture",digest,factory);e!=nil{t.Fatal(e)}
 h.s.reg.Register(factory(""))
 a,_:=h.st.GetApp("a");a.AllowedOperations=append(a.AllowedOperations,op.Name);if e:=h.st.UpsertApp(a);e!=nil{t.Fatal(e)}
 spec:=connections.Connection{ID:"fixture:work",Provider:"fixture",AppID:"a",Environment:"local",Operations:[]string{op.Name}}
 c,e:=h.broker.Create(context.Background(),spec,"fixture-provider-secret");if e!=nil||c.AuthType!="reviewed_bearer"||c.ReviewDigest!=digest{t.Fatal("reviewed named connection failed",e)}
 if _,e=h.broker.Resolve(c.ID,model.App{ID:"b",Environment:"local",Status:"active"},op);e==nil{t.Fatal("foreign connection resolved")}
 other:=op;other.ReviewDigest=model.Digest("changed");if _,e=h.broker.Resolve(c.ID,a,other);e==nil{t.Fatal("changed review resolved")}
 if e=connector.ValidateInput(op,map[string]any{"unexpected":true});e==nil{t.Fatal("reviewed schema ignored")}
 pub,priv,_:=ed25519.GenerateKey(rand.Reader);signer,_:=signedevidence.NewSigner(priv);h.s.EnableEvidenceSigner(signer)
 p:=h.run(t,op.Name,c.ID,"first",map[string]any{},202)
 if h.calls.Load()!=0{t.Fatal("preapproval dispatch")}
 if w:=h.decide(p.ApprovalID,"approve","{}","admin");w.Code!=200{t.Fatal("reviewed approval failed",w.Code)}
 if h.calls.Load()!=1{t.Fatal("wrong dispatch count")}
 rec,ok:=h.st.GetReceipt(p.ReceiptID);if !ok||signedevidence.Verify(rec.ExecutionAttestation,map[string]ed25519.PublicKey{signedevidence.KeyID(pub):pub})!=nil{t.Fatal("signed reviewed receipt absent")}
 p=h.run(t,op.Name,c.ID,"second",map[string]any{},202)
 if _,e=h.broker.Revoke(c.ID);e!=nil{t.Fatal(e)}
 if w:=h.decide(p.ApprovalID,"approve","{}","admin");w.Code!=409||h.calls.Load()!=1{t.Fatal("revoked connection dispatched")}
 _,_=json.Marshal(rec)
}
