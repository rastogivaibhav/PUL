package recording
import(
 "bytes"
 "encoding/json"
 "io"
 "sort"
)
// CompareSchemas compares operator-supplied JSON Schema documents structurally.
// It is conservative: any changed existing keyword is incompatible, new
// optional properties are reported as additive. No upstream request is made.
type Drift struct{ Breaking bool `json:"breaking"`; Additive bool `json:"additive"` }
func CompareSchemas(before,after []byte)(Drift,error){
 parse:=func(raw []byte)(map[string]any,error){
  if len(raw)==0||len(raw)>1<<20||!strictSchemaJSON(raw){return nil,ErrInvalid}
  d:=json.NewDecoder(bytes.NewReader(raw));d.UseNumber()
  var v map[string]any;if d.Decode(&v)!=nil||v==nil{return nil,ErrInvalid}
  if d.Decode(new(any))!=io.EOF{return nil,ErrInvalid};return v,nil
 }
 a,e:=parse(before);if e!=nil{return Drift{},e};b,e:=parse(after);if e!=nil{return Drift{},e}
 var compare func(map[string]any,map[string]any,int)(Drift,error)
 compare=func(a,b map[string]any,depth int)(Drift,error){
  var out Drift;if depth>32{return out,ErrInvalid}
  required:=func(m map[string]any)([]string,bool){var r []string;v,ok:=m["required"];if !ok{return r,true};list,ok:=v.([]any);if !ok{return nil,false};seen:=map[string]bool{};for _,item:=range list{s,ok:=item.(string);if !ok||seen[s]{return nil,false};seen[s]=true;r=append(r,s)};sort.Strings(r);return r,true}
  ra,ok:=required(a);if !ok{return out,ErrInvalid};rb,ok:=required(b);if !ok{return out,ErrInvalid}
  for _,v:=range rb{found:=false;for _,u:=range ra{if u==v{found=true}};if !found{out.Breaking=true}}
  for _,v:=range ra{found:=false;for _,u:=range rb{if u==v{found=true}};if !found{out.Breaking=true}}
  for k,v:=range a{if k=="properties"||k=="required"{continue};if w,ok:=b[k];!ok||modelDigest(v)!=modelDigest(w){out.Breaking=true}}
  for k:=range b{if k=="properties"||k=="required"{continue};if _,ok:=a[k];!ok{out.Breaking=true}}
  props:=func(m map[string]any)(map[string]any,bool){v,ok:=m["properties"];if !ok{return map[string]any{},true};p,ok:=v.(map[string]any);return p,ok}
  pa,ok:=props(a);if !ok{return out,ErrInvalid};pb,ok:=props(b);if !ok{return out,ErrInvalid}
  for k,v:=range pa{w,ok:=pb[k];if !ok{out.Breaking=true;continue};x,xok:=v.(map[string]any);y,yok:=w.(map[string]any);if !xok||!yok{if modelDigest(v)!=modelDigest(w){out.Breaking=true};continue};sub,err:=compare(x,y,depth+1);if err!=nil{return out,err};out.Breaking=out.Breaking||sub.Breaking;out.Additive=out.Additive||sub.Additive}
  for k:=range pb{if _,ok:=pa[k];!ok{out.Additive=true;if a["additionalProperties"]==false{out.Breaking=true}}}
  return out,nil
 }
 return compare(a,b,0)
}
func modelDigest(v any)string{raw,_:=json.Marshal(v);return string(raw)}

func strictSchemaJSON(raw []byte)bool{
 d:=json.NewDecoder(bytes.NewReader(raw));var walk func(int)bool
 walk=func(depth int)bool{
  if depth>32{return false};tok,e:=d.Token();if e!=nil{return false};delim,ok:=tok.(json.Delim);if !ok{return true}
  switch delim{
  case '{':seen:=map[string]bool{};for d.More(){key,e:=d.Token();s,ok:=key.(string);if e!=nil||!ok||seen[s]{return false};seen[s]=true;if !walk(depth+1){return false}}
  case '[':for d.More(){if !walk(depth+1){return false}}
  default:return false
  };_,e=d.Token();return e==nil
 }
 if !walk(0){return false};_,e:=d.Token();return e==io.EOF
}
