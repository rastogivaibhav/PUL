package main

import (
 "encoding/json"
 "errors"
 "fmt"
 "os"

 "github.com/vaibhav/pul/internal/openapigen"
)

// The offline command never reads runtime credentials or makes network calls.
func openapiCmd(args []string){
 if len(args)!=6||args[0]!="generate"||args[2]!="--provider"||args[4]!="--out"{cliFailure("usage: pul openapi generate <local-spec.json> --provider <name> --out <new-manifest.json>",2)}
 if err:=generateOpenAPIFile(args[1],args[5],args[3]);err!=nil{cliFailure("OpenAPI generation failed; check supported specification and new output path",3)}
 fmt.Println("generated catalogue-only pack; executable review required")
}
func generateOpenAPIFile(input,output,provider string)error{
 raw,err:=readRemoteRegularFile(input,openapigen.MaxInput,false);if err!=nil{return errors.New("specification unavailable")}
 m,err:=openapigen.Generate(raw,provider);if err!=nil{return err}
 b,err:=json.MarshalIndent(m,"","  ");if err!=nil||len(b)>4<<20{return errors.New("manifest exceeds output limit")}
 f,err:=os.OpenFile(output,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600);if err!=nil{return err}
 _,err=f.Write(append(b,'\n'));if err==nil{err=f.Sync()};if closeErr:=f.Close();err==nil{err=closeErr};if err!=nil{_ = os.Remove(output)}
 return err
}
