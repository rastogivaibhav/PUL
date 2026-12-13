package main

import (
 "encoding/json"
 "bytes"
 "io"
 "path/filepath"
 "github.com/vaibhav/pul/internal/connector"
 "github.com/vaibhav/pul/internal/connections"
 "errors"
 "fmt"
 "os"

 "github.com/vaibhav/pul/internal/openapigen"
)

// The offline command never reads runtime credentials or makes network calls.
func openapiCmd(args []string){
 if len(args)>0&&contributorCommand(args){return}
 if len(args)==4&&args[0]=="review"&&args[2]=="--provider"{
  raw,e:=readRemoteRegularFile(args[1],openapigen.MaxInput,false);if e!=nil{cliFailure("specification unavailable",3)};m,e:=openapigen.Generate(raw,args[3]);if e!=nil{cliFailure("invalid specification",3)}
  digest:=openapigen.ReviewDigest(m);if _,e=openapigen.Review(raw,args[3],digest);e!=nil{cliFailure("unsupported executable profile",3)}
  _=json.NewEncoder(os.Stdout).Encode(map[string]any{"reviewDigest":digest,"authProfile":"operator_bound_bearer","manifest":m,"notice":"Review every operation, destination and credential audience; this command grants nothing."});return
 }
 if len(args)==8&&args[0]=="install"&&args[2]=="--provider"&&args[4]=="--digest"&&args[6]=="--out"{if installReviewedFile(args[1],args[3],args[5],args[7])!=nil{cliFailure("review installation failed",3)};fmt.Println("wrote operator review file; activation requires explicit runtime configuration and restart");return}
 if len(args)!=6||args[0]!="generate"||args[2]!="--provider"||args[4]!="--out"{cliFailure("usage: pul openapi generate <local-spec.json> --provider <name> --out <new-manifest.json>",2)}
 if err:=generateOpenAPIFile(args[1],args[5],args[3]);err!=nil{cliFailure("OpenAPI generation failed; check supported specification and new output path",3)}
 fmt.Println("generated catalogue-only pack; executable review required")
}
func generateOpenAPIFile(input,output,provider string)error{
 raw,err:=readRemoteRegularFile(input,openapigen.MaxInput,false);if err!=nil{return errors.New("specification unavailable")}
 m,err:=openapigen.Generate(raw,provider);if err!=nil{return err}
 b,err:=json.MarshalIndent(m,"","  ");if err!=nil||len(b)>4<<20{return errors.New("manifest exceeds output limit")}
 return writeNewOpenAPIFile(output,b)
}
func writeNewOpenAPIFile(output string,b []byte)error{
 f,err:=os.OpenFile(output,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600);if err!=nil{return err}
 _,err=f.Write(append(b,'\n'));if err==nil{err=f.Sync()};if closeErr:=f.Close();err==nil{err=closeErr};if err!=nil{_ = os.Remove(output)}
 return err
}

type reviewedInstall struct{
 Spec string `json:"spec"`
 Provider string `json:"provider"`
 Digest string `json:"digest"`
 AuthProfile string `json:"authProfile"`
}
func installReviewedFile(source,provider,digest,output string)error{
 path,e:=filepath.Abs(source);if e!=nil{return e}
 raw,e:=readRemoteRegularFile(path,openapigen.MaxInput,false);if e!=nil{return e}
 if _,e=openapigen.Review(raw,provider,digest);e!=nil{return e}
 b,e:=json.MarshalIndent([]reviewedInstall{{path,provider,digest,"operator_bound_bearer"}},"","  ");if e!=nil{return e}
 return writeNewOpenAPIFile(output,b)
}
func loadReviewedPacks(config string,reg *connector.Registry,broker *connections.Manager)error{
 bad:=errors.New("invalid reviewed pack configuration")
 if reg==nil||broker==nil{return bad}
 raw,e:=readRemotePrivateFile(config,64<<10);if e!=nil{return bad}
 var rows []reviewedInstall;d:=json.NewDecoder(bytes.NewReader(raw));d.DisallowUnknownFields()
 if d.Decode(&rows)!=nil||d.Decode(new(any))!=io.EOF||len(rows)==0||len(rows)>32{return bad}
 // Canonical configuration prevents duplicate fields and case aliases.
 b,e:=json.Marshal(rows);var compact bytes.Buffer
 if e!=nil||json.Compact(&compact,raw)!=nil||!bytes.Equal(b,compact.Bytes()){return bad}
 seen:=map[string]bool{};ops:=map[string]bool{};for _,op:=range reg.Operations(){ops[op.Name]=true}
 packs:=[]*openapigen.Reviewed{}
 for _,row:=range rows{
  if !filepath.IsAbs(row.Spec)||row.AuthProfile!="operator_bound_bearer"||seen[row.Provider]{return bad};seen[row.Provider]=true
  if _,exists:=reg.Connector(row.Provider);exists{return bad}
  spec,e:=readRemoteRegularFile(row.Spec,openapigen.MaxInput,false);if e!=nil{return bad}
  p,e:=openapigen.Review(spec,row.Provider,row.Digest);if e!=nil{return bad}
  for _,op:=range p.Operations(){if ops[op.Name]{return bad};ops[op.Name]=true}
  packs=append(packs,p)
 }
 // No hot registration: caller must run before serving. Startup aborts on
 // error; no partial executable set is published to requests.
 for _,p:=range packs{if e:=broker.RegisterReviewedProvider(p.Provider(),p.Digest(),func(token string)connections.ScopedConnector{return p.Scoped(token)});e!=nil{return bad};reg.Register(p)}
 return nil
}

func contributorCommand(args []string)bool{
 fail:=func(){cliFailure("invalid contributor command or specification",3)}
 switch args[0]{
 case "scaffold":
  if len(args)!=3||args[1]!="--out"{fail()};if writeNewOpenAPIFile(args[2],[]byte(openapigen.Scaffold))!=nil{fail()};return true
 case "validate":
  if len(args)!=4||args[2]!="--provider"{fail()}
  raw,e:=readRemoteRegularFile(args[1],openapigen.MaxInput,false);if e!=nil{fail()};m,e:=openapigen.Generate(raw,args[3]);if e!=nil{fail()}
  digest:=openapigen.ReviewDigest(m);if _,e=openapigen.Review(raw,args[3],digest);e!=nil{fail()};_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"operations":len(m.Operations),"reviewDigest":digest,"status":"valid_review_candidate"});return true
 case "diff":
  if len(args)!=5||args[3]!="--provider"{fail()}
  a,e:=readRemoteRegularFile(args[1],openapigen.MaxInput,false);if e!=nil{fail()};b,e:=readRemoteRegularFile(args[2],openapigen.MaxInput,false);if e!=nil{fail()}
  old,e:=openapigen.Generate(a,args[4]);if e!=nil{fail()};next,e:=openapigen.Generate(b,args[4]);if e!=nil{fail()}
  _=json.NewEncoder(os.Stdout).Encode(openapigen.Compare(old,next));return true
 case "docs","fixtures":
  if len(args)<8||args[2]!="--provider"||args[4]!="--digest"||args[6]!="--out"{fail()}
  raw,e:=readRemoteRegularFile(args[1],openapigen.MaxInput,false);if e!=nil{fail()}
  p,e:=openapigen.Review(raw,args[3],args[5]);if e!=nil{fail()}
  var data []byte
  if args[0]=="docs"{if len(args)!=8{fail()};doc,e:=openapigen.ContributorDocs(p);if e!=nil{fail()};data=[]byte(doc)}else{
   if len(args)!=12||args[8]!="--app"||args[10]!="--namespace"{fail()};rows,e:=openapigen.SyntheticFixtures(p,args[9],args[11]);if e!=nil{fail()};data,e=json.MarshalIndent(rows,"","  ");if e!=nil{fail()}
  }
  if len(data)>openapigen.MaxInput||writeNewOpenAPIFile(args[7],data)!=nil{fail()};return true
 }
 return false
}
