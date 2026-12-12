package main
import("context";"encoding/json";"flag";"fmt";"io";"net/http";"net/url";"os";"strconv";"time";"github.com/vaibhav/pul/internal/discovery")
func discoveryCmd(action string,args []string){
 target:="";if action!="list"{if len(args)==0{cliFailure("search words or operation required",2)};target=args[0];args=args[1:]}
 fs:=flag.NewFlagSet(action,flag.ContinueOnError);fs.SetOutput(io.Discard)
 app:=fs.String("app","","app scope");connection:=fs.String("connection","","named connection scope");provider:=fs.String("provider","","provider");risk:=fs.String("risk","","risk");limit:=fs.Int("limit",25,"limit");page:=fs.String("page-token","","page token");version:=fs.String("version","","operation version");language:=fs.String("language","python","snippet language");asJSON:=fs.Bool("json",false,"JSON output")
 if fs.Parse(args)!=nil||fs.NArg()!=0||*app!=""&&!safeAppID(*app){cliFailure("invalid discovery arguments",2)}
 q:=url.Values{};if *app!=""{q.Set("app",*app)};if *connection!=""{q.Set("connection",*connection)};if *version!=""{q.Set("version",*version)}
 path:="/v1/operations"
 switch action{case "search":path="/v1/search";q.Set("q",target);q.Set("provider",*provider);q.Set("risk",*risk);q.Set("limit",strconv.Itoa(*limit));q.Set("pageToken",*page)
 case "describe":path="/v1/describe/"+url.PathEscape(target)
 case "snippet":path="/v1/snippet/"+url.PathEscape(target);q.Set("language",*language)}
 auth:=func(r *http.Request){if *app!=""{r.Header.Set("X-PUL-App",*app);r.Header.Set("Authorization","Bearer "+os.Getenv("PUL_APP_TOKEN"))}else{r.Header.Set("X-PUL-Admin-Token",os.Getenv("PUL_ADMIN_TOKEN"))}}
 status,raw,err:=requestLocal(context.Background(),base(),"GET",path+"?"+q.Encode(),nil,auth,10*time.Second)
 if err!=nil{cliFailure("discovery unavailable",7)};if code:=httpExit(status);code!=0{cliFailure("discovery rejected",code)}
 if action=="snippet"&&!*asJSON{var result discovery.Snippet;if json.Unmarshal(raw,&result)!=nil{cliFailure("invalid snippet response",7)};for _,p:=range result.Prerequisites{fmt.Fprintln(os.Stderr,p)};fmt.Print(result.Code);return}
 fmt.Println(string(raw))
}
