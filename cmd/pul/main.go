package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
 "net"
 "os/signal"
 "syscall"
 "sync"
 "errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vaibhav/pul/connectors/github"
	"github.com/vaibhav/pul/connectors/gmail"
	"github.com/vaibhav/pul/connectors/jira"
	"github.com/vaibhav/pul/connectors/publicdata"
	"github.com/vaibhav/pul/connectors/rest"
	"github.com/vaibhav/pul/connectors/servicenow"
	"github.com/vaibhav/pul/connectors/slack"
	"github.com/vaibhav/pul/internal/catalog"
	"github.com/vaibhav/pul/internal/connector"
	"github.com/vaibhav/pul/internal/connections"
	"github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/fixtures"
 "github.com/vaibhav/pul/internal/recording"
	"github.com/vaibhav/pul/internal/pack"
	"github.com/vaibhav/pul/internal/secret"
	"github.com/vaibhav/pul/internal/server"
	"github.com/vaibhav/pul/internal/sqlstore"
	"github.com/vaibhav/pul/internal/store"
)

const defaultURL = "http://localhost:8080"

func dataPath() string {
	if p := os.Getenv("PUL_STATE"); p != "" {
		return p
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".pul", "pul.db.json")
}
func secretPath() string {
	if p := os.Getenv("PUL_SECRETS"); p != "" {
		return p
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".pul", "secrets.json")
}
func acquireVaultLease() func(){
 lease,err:=secret.AcquireLease(secretPath());if err!=nil{log.Fatal("credential vault unavailable: ",err)}
 return func(){_ = lease.Close()}
}
func localSecrets() secret.Store {
	if os.Getenv("PUL_SECRET_MODE") == "env" {
		return secret.EnvStore{Prefix: "PUL_"}
	}
	s, err := secret.NewEncryptedFileStore(secretPath())
	if err != nil { log.Fatal("encrypted secret store unavailable: ",err) }
	return s
}
func registry(secrets secret.Store) *connector.Registry {
	r := connector.NewRegistry(github.New(secrets), jira.New(secrets), gmail.New(secrets), rest.New(secrets), slack.New(secrets), servicenow.New(secrets), publicdata.New("ons", secrets), publicdata.New("environment_agency", secrets), publicdata.New("companies_house", secrets))
	if dir := os.Getenv("PUL_PACKS_DIR"); dir != "" {
		manifests, err := pack.LoadDir(dir)
		if err != nil {
			log.Printf("warning: cannot load integration packs from %s: %v", dir, err)
		} else {
			for _, m := range manifests {
				if errs := pack.Validate(m); len(errs) > 0 {
					log.Printf("warning: skipping invalid pack %s: %s", m.Provider, strings.Join(errs, "; "))
					continue
				}
				r.Register(pack.NewConnector(m))
			}
		}
	}
	return r
}
func usage() {
	fmt.Println(`PUL - Portable Utility Layer

Commands:
  pul init [--operator-token-file <newfile>]
  pul start [addr]
  pul status
  pul federation keygen <new-private-file> <new-public-file>
  pul federation identity | discover <peer-id> | revoke <peer-id> | status <receipt-id> | envelope <receipt-id>
  pul federation verify <envelope> <source-history> <destination-history> <source-runtime-pub> <destination-runtime-pub> <source-evidence-pub> <destination-evidence-pub> <source-head> <destination-head>
  pul release keygen <new-private-file> <new-public-file>
  pul release bundle|sign|verify <version> <commit> <target> ...
  pul evidence keygen <new-private-file> <new-public-file>
  pul evidence verify <bundle> <trusted-public-file> [additional-public-files]
  pul evidence verify-history <history> <pinned-head> <trusted-public-file> [additional-public-files]
  pul recording drift <baseline-schema.json> <observed-schema.json>
  pul recording drift-upstream <baseline-schema.json> <https-url>
  pul fixture validate <catalog.json>
  pul fixture key <operation> --namespace <name> --input <json>
  pul test --mode mock|replay --fixtures <catalog.json>
  pul mcp serve --app <id> --token-file <private-file> [--runtime http://127.0.0.1:8080]
  pul mcp remote --listen <addr> --host <authority> --tls-cert <file> --tls-key <private-file> [--runtime http://127.0.0.1:8080] [--oauth-config <private-file>]
  pul config validate <pul.yaml>
  pul config plan <pul.yaml> --app <id> --profile <name> --bind alias=provider:name
  pul config apply <pul.yaml> --app <id> --profile <name> --bind alias=provider:name --expected-revision <n> --plan-digest <digest> --confirm
  pul config export|events --app <id>
  pul stop
  pul doctor --json [--app <id> --connection <name>]
  pul store import-json <legacy-file>
  pul store backup <backup-file>
  pul store restore <backup-file>

  pul app register <name> --token-file <newfile>
  pul app list
  pul app rotate <app-id> --token-file <newfile>
  pul app revoke <app-id>
  pul app allow <app-id> <operation>
  pul app grant <app-id> <operation> --approval-required
  pul app deny <app-id> <operation>
  pul app undeny <app-id> <operation>
  pul app policy <app-id> <rules.json>
  pul app approval-required <app-id> <operation>

  pul connect github|gmail|slack [--oauth (GitHub only)] --name <name> --app <app-id> [--environment local] [--operations op1,op2]
  pul connection list|test|revoke|rotate <provider:name>
  pul connection migrate <provider:name> --app <app-id>
  pul connector list
  pul connector test <provider>
  pul connector auth set <provider> --stdin

  pul catalog import --app-file <app.json> --functions-file <functions.json> [--pack]
  pul catalog import-dir --source <apps-dir> --out <packs-dir>

  pul openapi scaffold --out <new-spec.json>
  pul openapi validate <spec> --provider <name>
  pul openapi diff <old-spec> <new-spec> --provider <name>
  pul openapi docs <spec> --provider <name> --digest <review-digest> --out <new-doc.md>
  pul openapi fixtures <spec> --provider <name> --digest <review-digest> --out <new-fixtures.json> --app <id> --namespace <name>
  pul openapi generate <local-spec.json> --provider <name> --out <new-manifest.json>
  pul openapi review <local-spec.json> --provider <name>
  pul openapi install <local-spec.json> --provider <name> --digest <review-digest> --out <new-review.json>
  pul pack list --dir <packs-dir>
  pul pack validate --dir <packs-dir>
  pul pack docs --dir <packs-dir> --out <docs-dir>

  pul search <words> [--app <id>] [--provider <name>] [--limit <n>] [--page-token <token>]
  pul describe <operation> [--app <id>] [--version <version>] --json
  pul snippet <operation> --language curl|python|typescript|go|mcp [--app <id>]
  pul operation list
  pul operation describe <operation>

  pul run <operation> --app <app-id> --input '<json>' [--connection github:name] [--idempotency-key <key>] [--mode live|mock|replay] [--fixture-namespace <name>]

  pul approvals list
  pul approve <approval-id>
  pul reject <approval-id>
  pul receipts list [--app <id>] [--status <status>] [--limit <n>]
  pul receipts export --format jsonl --redacted [--app <id>]
  pul diagnostics
  pul probe <read-operation> --allow-live-read --app <id> [--connection <provider:name>] [--input-file <json>]
  pul receipt show <receipt-id>

Env:
  PUL_URL       runtime URL, default http://localhost:8080
  PUL_STATE     local state path, default ~/.pul/pul.db.json
  PUL_STORE     storage mode: auto|sql|file, default SQLite (file is explicit legacy mode)
  PUL_DB_DRIVER sqlite (bundled; no external DB required)
  PUL_DB_DSN    SQLite local file path, default ~/.pul/pul.sqlite; no silent fallback
  PUL_SECRETS   encrypted secrets file path, default ~/.pul/secrets.json
  PUL_APP_TOKEN bearer token used by pul run / write commands
  PUL_PACKS_DIR  directory containing PUL integration packs

Live connector env examples:
  PUL_GITHUB_TOKEN, PUL_SLACK_TOKEN, PUL_GMAIL_TOKEN
  PUL_CONNECTOR_JIRA_BASE_URL, PUL_CONNECTOR_JIRA_EMAIL, PUL_CONNECTOR_JIRA_TOKEN
  PUL_CONNECTOR_SERVICENOW_BASE_URL, PUL_CONNECTOR_SERVICENOW_USER, PUL_CONNECTOR_SERVICENOW_PASSWORD
  PUL_REST_ALLOWLIST comma-separated host allowlist for api.rest.*`)
}
func main() {
	if len(os.Args) == 2 && (os.Args[1] == "version" || os.Args[1] == "--version") {
		printVersion()
		return
	}
	if len(os.Args) < 2 {
		usage()
		return
	}
	// MCP never loads the general operator or application credential environment.
 if os.Args[1]=="mcp"{mcpCmd(os.Args[2:]);return}
 if len(os.Args)>=3&&os.Args[1]=="federation"&&os.Args[2]=="keygen"{federationKeygen(os.Args[3:]);return}
 if len(os.Args)>=3&&os.Args[1]=="federation"&&os.Args[2]=="verify"{federationVerify(os.Args[3:]);return}
 if os.Args[1]=="openapi"{openapiCmd(os.Args[2:]);return}
 if os.Args[1]=="release"{releaseCmd(os.Args[2:]);return}
 if os.Args[1]=="evidence"{evidenceCmd(os.Args[2:]);return}
 if os.Args[1]=="recording"{recordingCmd(os.Args[2:]);return}
 if os.Args[1]=="fixture"||os.Args[1]=="test"{fixtureCmd(os.Args[1],os.Args[2:]);return}
 if err:=loadTokenFiles();err!=nil{cliFailure("credential file invalid",3)}
 switch os.Args[1] {
	case "config":configCmd(os.Args[2:])
 case "federation":federationCmd(os.Args[2:])
	case "init":
		initCmd()
	case "start":
		startCmd()
	case "status":
  get("/ready")
 case "stop":post("/v1/runtime/stop",map[string]any{})
 case "doctor":doctorCmd(os.Args[2:])
	case "store":
		storeCmd(os.Args[2:])
	case "app":
		appCmd(os.Args[2:])
	case "connect":
		connectCmd(os.Args[2:])
	case "connection":
		connectionCmd(os.Args[2:])
	case "connector", "connectors":
		connectorCmd(os.Args[2:])
	case "catalog":
		catalogCmd(os.Args[2:])
	case "pack", "packs":
		packCmd(os.Args[2:])
	case "search","describe","snippet":discoveryCmd(os.Args[1],os.Args[2:])
 case "operation", "operations":
		opsCmd(os.Args[2:])
	case "run":
		runCmd(os.Args[2:])
	case "approvals":
		approvalsCmd(os.Args[2:])
	case "approve":
		decide(os.Args[2:], "approve")
	case "reject":
		decide(os.Args[2:], "reject")
	case "receipts":
  receiptsCmd(os.Args[2:])
 case "diagnostics":get("/v1/diagnostics")
 case "probe":probeCmd(os.Args[2:])
	case "receipt":
		receiptCmd(os.Args[2:])
	default:
		usage()
	}
}
func initCmd() {
 args:=os.Args[2:];if len(args)!=0&&(len(args)!=2||args[0]!="--operator-token-file"){cliFailure("invalid init arguments",2)}
 if len(args)==2{if err:=writeNewToken(args[1],model.GenerateToken());err!=nil{cliFailure("cannot create protected operator token file",7)}}
 defer acquireVaultLease()()
	st, mode, err := openStore()
	if err != nil { log.Fatal(err) }
	if closer,ok:=st.(io.Closer);ok { if err:=closer.Close();err!=nil{log.Fatal(err)} }
	_, _ = localSecrets().List("")
	fmt.Println("PUL initialized; store:",mode)
	fmt.Println("secrets:",secretPath())
}
func startCmd() {
 defer acquireVaultLease()()
 addr:="127.0.0.1:8080"
 if len(os.Args)>3{cliFailure("invalid start arguments",2)}
 if len(os.Args)==3{addr=os.Args[2]}
 if os.Getenv("PUL_ADMIN_TOKEN")==""{cliFailure("operator credential required for local startup",3)}
 if configCheck().Status!="pass"{cliFailure("invalid runtime configuration",2)}
 host,port,err:=net.SplitHostPort(addr);if err!=nil||port==""{cliFailure("invalid listen address",2)}
 if host=="localhost"{host="127.0.0.1";addr=net.JoinHostPort(host,port)}
 ip:=net.ParseIP(host);if ip==nil||!ip.IsLoopback(){if os.Getenv("PUL_ALLOW_NETWORK_LISTEN")!="true"{cliFailure("non-loopback listener requires explicit container/network opt-in",2)}}
	st, mode, err := openStore()
 if err != nil {cliFailure("local store unavailable",7)}
 if closer,ok:=st.(io.Closer);ok{defer closer.Close()}
	if recovery,ok:=st.(interface{RecoverInterrupted(context.Context)error});ok{if err:=recovery.RecoverInterrupted(context.Background());err!=nil{log.Fatal(err)}}
	secrets:=localSecrets()
 var manager *connections.Manager
 if _,ok:=secrets.(*secret.EncryptedFileStore);ok{
  manager=connections.New(secrets,func(token string)connections.ScopedConnector{return github.NewScoped(token)})
  if err:=manager.RegisterTokenProvider("gmail","email.gmail.search",func(token string)connections.ScopedConnector{return gmail.NewScoped(token)});err!=nil{log.Fatal(err)}
  if err:=manager.RegisterTokenProvider("slack","",func(token string)connections.ScopedConnector{return slack.NewScoped(token)});err!=nil{log.Fatal(err)}
  if os.Getenv("PUL_GITHUB_OAUTH_CLIENT_ID")!=""||os.Getenv("PUL_GITHUB_OAUTH_CLIENT_SECRET")!=""||os.Getenv("PUL_GITHUB_OAUTH_REDIRECT")!=""{
   redirect:=os.Getenv("PUL_GITHUB_OAUTH_REDIRECT");if redirect!="http://"+addr+"/v1/oauth/github/callback"{log.Fatal("OAuth callback must match explicit loopback listener")}
   if err:=manager.ConfigureGitHubOAuth(connections.OAuthConfig{ClientID:os.Getenv("PUL_GITHUB_OAUTH_CLIENT_ID"),ClientSecret:os.Getenv("PUL_GITHUB_OAUTH_CLIENT_SECRET"),RedirectURI:redirect});err!=nil{log.Fatal(err)}
  }
 }
 reg:=registry(secrets)
 if path:=os.Getenv("PUL_REVIEWED_PACKS_FILE");path!=""{if manager==nil||loadReviewedPacks(path,reg,manager)!=nil{cliFailure("reviewed pack configuration unavailable or invalid",3)}}
 srv:=server.NewWithConnections(st,reg,manager)
 if path:=os.Getenv("PUL_EVIDENCE_SIGNING_KEY_FILE");path!=""{signer,err:=loadEvidenceSigner(path);if err!=nil{cliFailure("invalid evidence signing key",3)};srv.EnableEvidenceSigner(signer)}
 if path:=os.Getenv("PUL_FIXTURE_FILE");path!=""{catalog,err:=fixtures.Load(path,reg.Operations());if err!=nil{cliFailure("invalid operator fixture catalogue",2)};srv.EnableFixtures(catalog)}
 var recordingStore *recording.Store
 if dir:=os.Getenv("PUL_RECORDING_DIR");dir!=""{
  if ip==nil||!ip.IsLoopback(){cliFailure("recording requires local listener",2)}
  rs,err:=recording.Open(dir,os.Getenv("PUL_RECORDING_KEY_FILE"),recording.Scope{App:os.Getenv("PUL_RECORDING_APP"),Operation:os.Getenv("PUL_RECORDING_OPERATION"),Connection:os.Getenv("PUL_RECORDING_CONNECTION")},os.Getenv("PUL_RECORDING_PREVIOUS_KEY_FILE"));if err!=nil{cliFailure("invalid recording configuration",2)};srv.EnableRecordings(rs);recordingStore=rs;defer rs.Close()
 }
 var fed *federationService
 if path:=os.Getenv("PUL_FEDERATION_CONFIG_FILE");path!=""{
  if ip==nil||!ip.IsLoopback(){cliFailure("federation requires a loopback runtime administration listener",2)}
  fed,err=prepareFederation(path,reg.Operations(),secrets);if err!=nil{cliFailure("federation configuration unavailable or invalid",3)}
  defer fed.close();srv.EnableFederation(fed.node)
  if fed.execution{handler,e:=srv.EnableFederationExecution(fed.authority);if e!=nil{cliFailure("federation execution configuration unavailable or invalid",3)};fed.server.Handler=handler}
 }
 stop:=make(chan struct{});var once sync.Once
 srv.EnableShutdown(func(){once.Do(func(){close(stop)})})
 listener,err:=net.Listen("tcp",addr);if err!=nil{cliFailure("local listener unavailable",7)}
 fmt.Println("PUL runtime listening on",listener.Addr(),"store=",mode)
 httpServer:=&http.Server{Handler:srv.Handler(),ReadHeaderTimeout:5*time.Second,ReadTimeout:15*time.Second,IdleTimeout:60*time.Second,MaxHeaderBytes:32<<10}
 serveErr:=make(chan error,1);go func(){serveErr<-httpServer.Serve(listener)}()
 ctx,cancel:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer cancel()
 var fedErr <-chan error
 if fed!=nil{fedErr=fed.start(ctx)}
 if recordingStore!=nil{go func(){ticker:=time.NewTicker(time.Hour);defer ticker.Stop();for{select{case <-ctx.Done():return;case <-stop:return;case now:=<-ticker.C:if _,err:=recordingStore.Prune(now);err!=nil{log.Print("recording retention sweep failed")}}}}()}
 federationFailed:=false
 select{case err:=<-serveErr:if !errors.Is(err,http.ErrServerClosed){cliFailure("runtime listener failed",7)};return;case <-fedErr:federationFailed=true;case <-ctx.Done():case <-stop:}
 if fed!=nil{fed.close()}
 shutdown,cancelShutdown:=context.WithTimeout(context.Background(),90*time.Second);defer cancelShutdown()
 if err:=httpServer.Shutdown(shutdown);err!=nil{_ = httpServer.Close();cliFailure("shutdown incomplete; reconcile interrupted executions before retry",7)}
 if federationFailed{cliFailure("federation listener failed; runtime stopped",7)}
 fmt.Println("PUL stopped")
}

func defaultSQLitePath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".pul", "pul.sqlite")
}

func sqlitePath() (string,error) {
	if driver:=os.Getenv("PUL_DB_DRIVER");driver!=""&&driver!="sqlite"{return "",fmt.Errorf("unsupported SQL driver: %s",driver)}
	if dsn:=os.Getenv("PUL_DB_DSN");dsn!=""{return dsn,nil}
	return defaultSQLitePath(),nil
}
func openStore() (server.StoreAPI, string, error) {
	mode:=strings.ToLower(os.Getenv("PUL_STORE"))
	if mode=="file"{
		if os.Getenv("PUL_DB_DRIVER")!=""||os.Getenv("PUL_DB_DSN")!=""{return nil,"file",fmt.Errorf("conflicting store configuration")}
		st,err:=store.New(dataPath());return st,"file",err
	}
	if mode!=""&&mode!="auto"&&mode!="sql"{return nil,mode,fmt.Errorf("unsupported store mode")}
	path,err:=sqlitePath();if err!=nil{return nil,"sql:sqlite",err}
	st,err:=sqlstore.Open(context.Background(),"sqlite",path);if err!=nil{return nil,"sql:sqlite",err}
	if _,err:=os.Stat(dataPath());err==nil {
		if !st.HasImported(context.Background(),dataPath()){st.Close();return nil,"sql:sqlite",fmt.Errorf("legacy JSON exists; stop runtime and run pul store import-json %s or explicitly use PUL_STORE=file",dataPath())}
	} else if !os.IsNotExist(err){st.Close();return nil,"sql:sqlite",err}
	return st,"sql:sqlite",nil
}

func storeCmd(args []string) {
	if len(args)!=2{log.Fatal("usage: pul store import-json|backup|restore <file>")}
	if strings.EqualFold(os.Getenv("PUL_STORE"),"file"){log.Fatal("store maintenance requires SQLite mode")}
	path,err:=sqlitePath();if err!=nil{log.Fatal(err)}
	ctx:=context.Background()
	switch args[0]{
	case "restore":
		err=sqlstore.Restore(ctx,args[1],path)
	case "import-json","backup":
		if args[0]=="backup"{if _,statErr:=os.Stat(path);statErr!=nil{log.Fatal(statErr)}}
		st,openErr:=sqlstore.Open(ctx,"sqlite",path);if openErr!=nil{log.Fatal(openErr)}
		if args[0]=="import-json"{err=st.ImportJSON(ctx,args[1])}else{err=st.Backup(ctx,args[1])}
		closeErr:=st.Close();if err==nil{err=closeErr}
	default:log.Fatal("unsupported store command")
	}
	if err!=nil{log.Fatal(err)}
	fmt.Println("store",args[0],"complete")
}
func base() string {
	if u := os.Getenv("PUL_URL"); u != "" {
		return strings.TrimRight(u, "/")
	}
	return defaultURL
}
func get(path string){cliRequest("GET",path,nil)}
func post(path string,v any){cliRequest("POST",path,v)}
func setAuth(req *http.Request) {
	if req.URL.Path=="/health"||req.URL.Path=="/ready"{return}
 if req.URL.Path == "/v1/execute" || req.URL.Path == "/mcp/call" {
		if token := os.Getenv("PUL_APP_TOKEN"); token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		return
	}
	if token := os.Getenv("PUL_ADMIN_TOKEN"); token != "" {
		req.Header.Set("X-PUL-Admin-Token", token)
	} else if token := os.Getenv("PUL_APP_TOKEN"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
}
func copyPretty(r io.Reader) {
	var v any
	b, _ := io.ReadAll(r)
	if json.Unmarshal(b, &v) == nil {
		out, _ := json.MarshalIndent(v, "", "  ")
		fmt.Println(string(out))
		return
	}
	fmt.Println(string(b))
}
func appCmd(args []string) {
	if len(args) < 1 {
		usage()
		return
	}
	switch args[0] {
 case "register","rotate":
  if len(args)!=4||args[2]!="--token-file"{cliFailure("registration or rotation requires --token-file <newfile>",2)}
  if args[0]=="register"{name:=args[1];id:="app_"+strings.ToLower(strings.ReplaceAll(name," ","_"));if !safeAppID(id){cliFailure("invalid application name",2)};issueAppToken("/v1/apps",model.App{ID:id,Name:name,Environment:"local",Status:"active",AllowedOperations:[]string{},DeniedOperations:[]string{},ApprovalRequired:[]string{}},args[3])
  }else{if !safeAppID(args[1]){cliFailure("invalid app ID",2)};issueAppToken("/v1/apps/"+args[1]+"/rotate",map[string]any{},args[3])}
 case "list":get("/v1/apps")
 case "revoke":if len(args)!=2||!safeAppID(args[1]){cliFailure("app ID required",2)};post("/v1/apps/"+args[1]+"/revoke",map[string]any{})
 	case "policy":
 if len(args)!=3{log.Fatal("usage: pul app policy <app-id> <rules.json>")};raw,err:=os.ReadFile(args[2]);if err!=nil{log.Fatal(err)};if !json.Valid(raw){log.Fatal("invalid policy JSON")};post("/v1/apps/"+args[1]+"/policy",json.RawMessage(raw))
 case "grant":
        if len(args)!=4 || args[3]!="--approval-required" || !safeAppID(args[1]) || args[2]=="" || strings.ContainsAny(args[2],"/?#%") || args[2]=="." || args[2]==".." {
            cliFailure("usage: pul app grant <app-id> <operation> --approval-required",2)
            return
        }
        post("/v1/apps/"+args[1]+"/grant-approval/"+args[2],map[string]any{})
 case "allow", "deny", "undeny", "approval-required":
		if len(args) < 3 {
			log.Fatalf("usage: pul app %s <app-id> <operation>", args[0])
		}
		post("/v1/apps/"+args[1]+"/"+args[0]+"/"+args[2], map[string]any{})
	default:
		usage()
	}
}
func connectorCmd(args []string) {
	if len(args) == 0 || args[0] == "list" {
		get("/v1/connectors")
		return
	}
	if args[0] == "test" && len(args) >= 2 {
		get("/v1/connectors/" + args[1])
		return
	}
	if len(args) >= 3 && args[0] == "auth" && args[1] == "set" {
		provider := args[2]
		if len(args)!=4||args[3]!="--stdin"{log.Fatal("legacy credential entry requires --stdin with protected JSON; command-line secrets are rejected")}
        defer acquireVaultLease()()
        values,err:=readLegacyCredentialJSON(os.Stdin)
        if err!=nil{log.Fatal(err)}
        if !validCredentialField(provider){log.Fatal("invalid provider")}
        secrets := localSecrets()
		for k, v := range values {
			if err := secrets.Put("connector/"+provider+"/"+k, []byte(v)); err != nil {
				log.Fatal(err)
			}
		}
		fmt.Printf("stored %d encrypted credential field(s) for %s\n", len(values), provider)
		return
	}
	usage()
}
func opsCmd(args []string) {
	if len(args) == 0 {discoveryCmd("list",nil);return}
 if args[0] == "list" {
		discoveryCmd("list",args[1:])
		return
	}
	if args[0] == "describe" && len(args) >= 2 {
		discoveryCmd("describe",args[1:])
		return
	}
	usage()
}
func runCmd(args []string){
 req,err:=parseRunArgs(args)
 if err!=nil{cliFailure("invalid execution arguments",2)}
 result,code:=runLocalExecution(context.Background(),base(),os.Getenv("PUL_APP_TOKEN"),req)
 json.NewEncoder(os.Stdout).Encode(result)
 if code!=0{os.Exit(code)}
}
func approvalsCmd(args []string) {
	if len(args) == 0 || args[0] == "list" {
		get("/v1/approvals")
		return
	}
	usage()
}
func decide(args []string, action string) {
	if len(args) < 1 {
		log.Fatal("missing approval id")
	}
	post("/v1/approvals/"+args[0]+"/"+action, map[string]any{})
}
func receiptCmd(args []string) {
	if len(args) == 2 && args[0] == "show" {
		get("/v1/receipts/" + args[1])
		return
	}
	usage()
}

func catalogCmd(args []string) {
	if len(args) == 0 {
		usage()
		return
	}
	switch args[0] {
	case "import":
		appFile := ""
		functionsFile := ""
		asPack := false
		for i := 1; i < len(args); i++ {
			switch args[i] {
			case "--app-file":
				if i+1 < len(args) {
					appFile = args[i+1]
					i++
				}
			case "--functions-file":
				if i+1 < len(args) {
					functionsFile = args[i+1]
					i++
				}
			case "--pack":
				asPack = true
			}
		}
		if appFile == "" || functionsFile == "" {
			log.Fatal("usage: pul catalog import --app-file <app.json> --functions-file <functions.json> [--pack]")
		}
		var v any
		var err error
		if asPack {
			v, err = catalog.ImportPack(appFile, functionsFile)
		} else {
			v, err = catalog.Import(appFile, functionsFile)
		}
		if err != nil {
			log.Fatal(err)
		}
		out, _ := json.MarshalIndent(v, "", "  ")
		fmt.Println(string(out))
	case "import-dir":
		source, outDir := "", ""
		for i := 1; i < len(args); i++ {
			switch args[i] {
			case "--source":
				if i+1 < len(args) {
					source = args[i+1]
					i++
				}
			case "--out":
				if i+1 < len(args) {
					outDir = args[i+1]
					i++
				}
			}
		}
		if source == "" || outDir == "" {
			log.Fatal("usage: pul catalog import-dir --source <apps-dir> --out <packs-dir>")
		}
		manifests, err := catalog.ImportDir(source, outDir)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("Imported %d integration packs into %s\n", len(manifests), outDir)
		for _, m := range manifests {
			fmt.Printf("- %s (%d operations, %s)\n", m.Provider, len(m.Operations), m.Maturity)
		}
	default:
		usage()
	}
}

func packCmd(args []string) {
	if len(args) == 0 {
		usage()
		return
	}
	dir := os.Getenv("PUL_PACKS_DIR")
	outDir := ""
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--dir":
			if i+1 < len(args) {
				dir = args[i+1]
				i++
			}
		case "--out":
			if i+1 < len(args) {
				outDir = args[i+1]
				i++
			}
		}
	}
	if dir == "" {
		log.Fatal("--dir or PUL_PACKS_DIR required")
	}
	manifests, err := pack.LoadDir(dir)
	if err != nil {
		log.Fatal(err)
	}
	switch args[0] {
	case "list":
		for _, m := range manifests {
			fmt.Printf("%s\t%d ops\t%s\n", m.Provider, len(m.Operations), m.Maturity)
		}
	case "validate":
		failed := false
		for _, m := range manifests {
			errs := pack.Validate(m)
			if len(errs) == 0 {
				fmt.Printf("OK  %s\n", m.Provider)
				continue
			}
			failed = true
			fmt.Printf("BAD %s\n", m.Provider)
			for _, e := range errs {
				fmt.Println("  -", e)
			}
		}
		if failed {
			os.Exit(1)
		}
	case "docs":
		if outDir == "" {
			log.Fatal("--out required")
		}
		if err := writePackDocs(manifests, outDir); err != nil {
			log.Fatal(err)
		}
		fmt.Println("Generated integration-pack docs in", outDir)
	default:
		usage()
	}
}

func writePackDocs(manifests []pack.Manifest, outDir string) error {
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return err
	}
	for _, m := range manifests {
		var b strings.Builder
		fmt.Fprintf(&b, "# %s PUL integration pack\n\n", m.DisplayName)
		fmt.Fprintf(&b, "Provider: `%s`  \nMaturity: `%s`  \nOperations: `%d`\n\n", m.Provider, m.Maturity, len(m.Operations))
		if m.Description != "" {
			fmt.Fprintf(&b, "%s\n\n", m.Description)
		}
		fmt.Fprintln(&b, "| Operation | Risk | Maturity | Protocol |")
		fmt.Fprintln(&b, "|---|---|---|---|")
		for _, op := range m.Operations {
			fmt.Fprintf(&b, "| `%s` | `%s` | `%s` | `%s` |\n", op.Operation.Name, op.Operation.Risk, op.Maturity, op.Protocol)
		}
		if err := os.WriteFile(filepath.Join(outDir, m.Provider+".md"), []byte(b.String()), 0644); err != nil {
			return err
		}
	}
	return nil
}
