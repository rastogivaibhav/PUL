package main
import("flag";"io";"log";"net/http";"net/url";"os";"strconv";"time")
func receiptsCmd(args []string){
 action:="list";if len(args)>0{action=args[0];args=args[1:]}
 if action!="list"&&action!="export"{log.Fatal("usage: pul receipts list|export")}
 fs:=flag.NewFlagSet(action,flag.ExitOnError);app:=fs.String("app","","application ID");status:=fs.String("status","","execution status");limit:=fs.Int("limit",100,"receipt limit");format:=fs.String("format","jsonl","export format");redacted:=fs.Bool("redacted",false,"redacted export")
 fs.Parse(args);if fs.NArg()!=0||*limit<1||*limit>1000{log.Fatal("invalid receipt arguments")}
 q:=url.Values{"limit":{strconv.Itoa(*limit)}};if *app!=""{q.Set("app",*app)};if *status!=""{q.Set("status",*status)}
 path:="/v1/receipts";if action=="export"{if *format!="jsonl"||!*redacted{log.Fatal("export requires --format jsonl --redacted")};path+="/export"}
 endpoint,err:=localProbeURL(base());if err!=nil{cliFailure("local runtime URL required",2)}
 req,err:=http.NewRequest("GET",endpoint+path+"?"+q.Encode(),nil);if err!=nil{log.Fatal("invalid receipt request")}
 if *app!=""{token:=os.Getenv("PUL_APP_TOKEN");if token==""{log.Fatal("PUL_APP_TOKEN required")};req.Header.Set("Authorization","Bearer "+token)}else{setAuth(req)}
 client:=localHTTPClient(30*time.Second)
 resp,err:=client.Do(req);if err!=nil{log.Fatal("receipt request failed")};defer resp.Body.Close()
 if resp.StatusCode!=200{log.Fatalf("receipt request failed (HTTP %d)",resp.StatusCode)}
 if resp.Header.Get("X-PUL-Truncated")=="true"{log.Print("receipt result truncated; adjust filters or limit")}
 if action=="export"{if _,err:=io.Copy(os.Stdout,io.LimitReader(resp.Body,16<<20));err!=nil{log.Fatal("export interrupted")};return}
 copyPretty(io.LimitReader(resp.Body,16<<20))
}
