package server

import (
 "bytes"
 "encoding/json"
 "fmt"
 "io"
 "math"
 "math/big"
 "strconv"
 "strings"
)

// The legacy connector API uses float64 input values. Reject duplicate keys,
// excessive nesting and decimal values that would silently round to a
// different JSON number before fingerprinting or executing a request.
func validateExecutionJSON(body []byte)error{
 d:=json.NewDecoder(bytes.NewReader(body));d.UseNumber()
 var visit func(int)error
 visit=func(depth int)error{
  if depth>64{return fmt.Errorf("JSON nesting limit")}
  token,err:=d.Token();if err!=nil{return err}
  switch v:=token.(type){
  case json.Delim:
   switch v{
   case '{':
    seen:=map[string]bool{}
    for d.More(){key,err:=d.Token();if err!=nil{return err};k,ok:=key.(string);if !ok||seen[k]{return fmt.Errorf("duplicate key")};seen[k]=true;if err=visit(depth+1);err!=nil{return err}}
   case '[':
    for d.More(){if err:=visit(depth+1);err!=nil{return err}}
   default:return fmt.Errorf("invalid delimiter")
   }
   _,err=d.Token();return err
  case json.Number:
   raw:=string(v);if len(raw)>64{return fmt.Errorf("number too long")}
   if i:=strings.IndexAny(raw,"eE");i>=0{exp,err:=strconv.Atoi(raw[i+1:]);if err!=nil||exp>308||exp< -308{return fmt.Errorf("exponent out of range")}}
   n,err:=strconv.ParseFloat(raw,64);if err!=nil||math.IsInf(n,0)||math.IsNaN(n){return fmt.Errorf("invalid number")}
   a,ok:=new(big.Rat).SetString(raw);if !ok{return fmt.Errorf("invalid decimal")}
   canonical,err:=json.Marshal(n);if err!=nil{return err}
   b,ok:=new(big.Rat).SetString(string(canonical));if !ok||a.Cmp(b)!=0{return fmt.Errorf("lossy number")}
  }
  return nil
 }
 if err:=visit(0);err!=nil{return err};if _,err:=d.Token();err!=io.EOF{return fmt.Errorf("trailing JSON")};return nil
}
