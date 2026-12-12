package main
import("strings";"testing")
func TestF04ProtectedLegacyJSON(t *testing.T){
 v,err:=readLegacyCredentialJSON(strings.NewReader(`{"token":"fixture","base_url":"https://example.invalid"}`));if err!=nil||v["token"]!="fixture"{t.Fatal("valid protected JSON rejected")}
 for _,raw:=range []string{`{"../token":"fixture"}`,`{"token":""}`,`{"token":"a\nb"}`,`{"token":4}`}{if _,err:=readLegacyCredentialJSON(strings.NewReader(raw));err==nil{t.Fatal("invalid protected JSON accepted")}}
}
