package connector

import(
 "encoding/json"
 "errors"
 "math"
 "regexp"
 "strconv"
 "strings"
 "unicode/utf8"
 "github.com/vaibhav/pul/internal/model"
)
var reviewDigest=regexp.MustCompile("^sha256:[a-f0-9]{64}$")
var segment=regexp.MustCompile("^[A-Za-z0-9_~-][A-Za-z0-9_.~-]{0,127}$")
var invalidReviewed=errors.New("input violates reviewed connector contract")
func ValidReviewDigest(s string)bool{return reviewDigest.MatchString(s)}
func ValidReviewedBearer(s string)bool{
 if len(s)==0||len(s)>4096{return false};for _,c:=range s{if c<=32||c>=127{return false}};return true
}
func ReviewedScalar(v any)(string,bool){
 switch x:=v.(type){
 case string:return x,len(x)<=4096&&utf8.ValidString(x)&&!strings.ContainsAny(x,"\x00\r\n")
 case bool:return strconv.FormatBool(x),true
 case float64:if math.IsNaN(x)||math.IsInf(x,0)||math.Abs(x)>9007199254740991{return "",false};return strconv.FormatFloat(x,'f',-1,64),true
 case int:return ReviewedScalar(float64(x))
 case json.Number:n,e:=x.Float64();if e!=nil{return "",false};return ReviewedScalar(n)
 default:return "",false
 }
}
func ReviewedPathValue(v any)(string,bool){s,ok:=ReviewedScalar(v);return s,ok&&segment.MatchString(s)&&s!="."&&s!=".."}
func ValidateReviewedInput(op model.Operation,input map[string]any)error{
 if !ValidReviewDigest(op.ReviewDigest)||op.ExecutionMode!="native"||op.Version!="legacy-v1"||input==nil{return invalidReviewed}
 raw,e:=json.Marshal(input);if e!=nil||len(raw)>1<<20{return invalidReviewed}
 count:=0;if !reviewValue(op.InputSchema,input,0,&count){return invalidReviewed}
 if path,ok:=input["path"].(map[string]any);ok{for _,v:=range path{if _,ok:=ReviewedPathValue(v);!ok{return invalidReviewed}}}
 if q,ok:=input["query"].(map[string]any);ok{for k,v:=range q{
  if a,ok:=v.([]any);ok{
   props,_:=op.InputSchema["properties"].(map[string]any);group,_:=props["query"].(map[string]any);fields,_:=group["properties"].(map[string]any);sc,_:=fields[k].(map[string]any)
   if k!="expand"||sc["pulQueryEncoding"]!="bracket-array"{return invalidReviewed}
   for _,x:=range a{if _,ok:=ReviewedScalar(x);!ok{return invalidReviewed}}
  }else if _,ok:=ReviewedScalar(v);!ok{return invalidReviewed}
 }}
 return nil
}
func reviewValue(sc map[string]any,v any,depth int,count *int)bool{
 *count++;if depth>12||*count>20000{return false}
 switch sc["type"]{
 case "object":
  m,ok:=v.(map[string]any);if !ok||m==nil||len(m)>64||sc["additionalProperties"]!=false{return false}
  props,ok:=sc["properties"].(map[string]any);if !ok{return false}
  var required []string
  switch a:=sc["required"].(type){case []string:required=a;case []any:for _,x:=range a{k,ok:=x.(string);if !ok{return false};required=append(required,k)};default:return false}
  for _,key:=range required{if _,ok:=m[key];!ok{return false}}
  for key,x:=range m{child,ok:=props[key].(map[string]any);if !ok||!reviewValue(child,x,depth+1,count){return false}}
  return true
 case "array":
  a,ok:=v.([]any);if !ok||a==nil||len(a)>100{return false};item,ok:=sc["items"].(map[string]any);if !ok{return false}
  for _,x:=range a{if !reviewValue(item,x,depth+1,count){return false}};return true
 case "string":x,ok:=v.(string);return ok&&reviewString(sc,x)
 case "boolean":_,ok:=v.(bool);return ok
 case "integer","number":
  var n float64
  switch x:=v.(type){case float64:n=x;case int:n=float64(x);case json.Number:var e error;n,e=x.Float64();if e!=nil{return false};default:return false}
  return !math.IsNaN(n)&&!math.IsInf(n,0)&&math.Abs(n)<=9007199254740991&&(sc["type"]!="integer"||math.Trunc(n)==n)
 }
 return false
}

// Reviewed string restrictions are enforced again at execution; the default
// byte budget and path/query transport restrictions remain unchanged.
func stringBounds(sc map[string]any)(int,int,bool){
 low,high:=0,65536
 for _,key:=range []string{"minLength","maxLength"}{
  raw,exists:=sc[key];if !exists{continue}
  var n float64
  switch v:=raw.(type){case int:n=float64(v);case int64:n=float64(v);case float64:n=v;case json.Number:var e error;n,e=v.Float64();if e!=nil{return 0,0,false};default:return 0,0,false}
  if math.IsNaN(n)||math.IsInf(n,0)||n<0||n>65536||math.Trunc(n)!=n{return 0,0,false}
  if key=="minLength"{low=int(n)}else{high=int(n)}
 }
 return low,high,low<=high
}
func reviewString(sc map[string]any,x string)bool{
 if len(x)>65536||!utf8.ValidString(x)||strings.ContainsRune(x,0){return false}
 low,high,ok:=stringBounds(sc);n:=utf8.RuneCountInString(x);if !ok||n<low||n>high{return false}
 if raw,exists:=sc["enum"];exists{
  a,ok:=raw.([]any);if !ok||len(a)==0||len(a)>128{return false}
  found:=false
  for _,v:=range a{s,ok:=v.(string);if !ok{return false};if s==x{found=true}}
  return found
 }
 return true
}

// ReviewedExample is a synthetic shape example, never imported example data
// or a policy resource. It conveys syntax, not permission to execute.
func ReviewedExample(op model.Operation)(map[string]any,bool){
 v,ok:=reviewExample(op.InputSchema,0);if !ok{return nil,false}
 m,ok:=v.(map[string]any);return m,ok&&ValidateReviewedInput(op,m)==nil
}
func reviewExample(sc map[string]any,depth int)(any,bool){
 if depth>12{return nil,false}
 switch sc["type"]{
 case "string":
  if raw,exists:=sc["enum"];exists{
   a,ok:=raw.([]any);if !ok{return nil,false};for _,v:=range a{if s,ok:=v.(string);ok&&reviewString(sc,s){return s,true}};return nil,false
  }
  if reviewString(sc,"example"){return "example",true};low,high,ok:=stringBounds(sc);if !ok{return nil,false};n:=7;if n<low{n=low};if n>high{n=high};s:=strings.Repeat("x",n);return s,reviewString(sc,s)
 case "integer","number":return float64(1),true
 case "boolean":return true,true
 case "array":return []any{},true
 case "object":
  props,ok:=sc["properties"].(map[string]any);if !ok{return nil,false}
  var keys []string;switch a:=sc["required"].(type){case []string:keys=a;case []any:for _,v:=range a{k,ok:=v.(string);if !ok{return nil,false};keys=append(keys,k)};default:return nil,false}
  out:=map[string]any{};for _,k:=range keys{child,ok:=props[k].(map[string]any);if !ok{return nil,false};v,ok:=reviewExample(child,depth+1);if !ok{return nil,false};out[k]=v};return out,true
 }
 return nil,false
}
