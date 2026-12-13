package openapigen

import (
 "encoding/json"
 "strings"
 "testing"
 "github.com/vaibhav/pul/internal/fixtures"
)
func TestF20ContributorArtifactsAndDrift(t *testing.T){
 m,e:=Generate([]byte(fixture),"fixture");if e!=nil{t.Fatal(e)}
 p,e:=Review([]byte(fixture),"fixture",ReviewDigest(m));if e!=nil{t.Fatal(e)}
 docs,e:=ContributorDocs(p);if e!=nil||!strings.Contains(docs,"api.fixture.getitem")||!strings.Contains(docs,"approval"){t.Fatal("documentation incomplete")}
 rows,e:=SyntheticFixtures(p,"a","synthetic");if e!=nil{t.Fatal(e)}
 raw,_:=json.Marshal(rows);cat,e:=fixtures.Parse(raw,p.Operations());if e!=nil||len(cat.Entries())!=2{t.Fatal("fixture conformance failed",e)}
 changed,e:=Generate([]byte(strings.Replace(fixture,"https://api.example.com/v1","https://api.example.com/v2",1)),"fixture");if e!=nil{t.Fatal(e)}
 report:=Compare(m,changed);if !report.ReviewRequired||len(report.Changed)!=2||!report.Breaking{t.Fatal("destination drift not detected")}
 same:=Compare(m,m);if same.Breaking||same.ReviewRequired{t.Fatal("unchanged manifest reported as drift")}
 formatting,e:=Generate([]byte(fixture+" "),"fixture");if e!=nil{t.Fatal(e)}
 same=Compare(m,formatting);if same.Breaking||!same.ReviewRequired{t.Fatal("source identity drift not separated from contract drift")}
}
