import * as vscode from "vscode";
import * as fs from "node:fs/promises";
import * as path from "node:path";
import {randomUUID} from "node:crypto";
import {Client,Profile,trustedLocal,validateProfile} from "./client";

const profileKey="pul.local.profile",secretKey="pul.local.app-token";
export function activate(ctx:vscode.ExtensionContext){
  let definition:vscode.McpStdioServerDefinition|undefined;
  const changed=new vscode.EventEmitter<void>();
  const allowed=()=>trustedLocal(vscode.workspace.isTrusted,vscode.env.remoteName,vscode.env.uiKind===vscode.UIKind.Web);
  function guard(){if(!allowed())throw Error("PUL requires a trusted local desktop workspace. Remote/web workspaces are not supported.");}
  async function client(){guard();const p=ctx.globalState.get<Profile>(profileKey),token=await ctx.secrets.get(secretKey);if(!p||!token)throw Error("Use PUL: Connect to local runtime first.");return new Client(p,token);}
  async function show(value:unknown){guard();const doc=await vscode.workspace.openTextDocument({language:"json",content:JSON.stringify(value,null,2)});await vscode.window.showTextDocument(doc,{preview:true});}
  async function choose(c:Client){const ops=await c.operations();const op=await vscode.window.showQuickPick(ops.map(o=>({label:o.name,description:o.description})),{placeHolder:"Choose a granted operation"});return op?.label;}
  function command(id:string,fn:()=>Promise<void>){ctx.subscriptions.push(vscode.commands.registerCommand("pul."+id,async()=>{try{guard();await fn();}catch{void vscode.window.showErrorMessage("PUL action unavailable or rejected. Check trusted local workspace, scoped runtime configuration and receipts; do not retry uncertain writes.");}}));}
  ctx.subscriptions.push(changed,vscode.lm.registerMcpServerDefinitionProvider("pul.local",{
    onDidChangeMcpServerDefinitions:changed.event,
    provideMcpServerDefinitions:()=>allowed()&&definition?[definition]:[],
    resolveMcpServerDefinition:async(server)=>{guard();if(!definition||server.label!==definition.label)throw Error("Explicit configuration required.");return definition;}
  }));
  command("connect",async()=>{
    const endpoint=await vscode.window.showInputBox({prompt:"Explicit local runtime URL",value:"http://127.0.0.1:8080",ignoreFocusOut:true});if(!endpoint)return;
    const app=await vscode.window.showInputBox({prompt:"Existing application ID"});if(!app)return;
    const token=await vscode.window.showInputBox({prompt:"Scoped application token only (not operator/provider token)",password:true,ignoreFocusOut:true});if(!token)return;
    const p=validateProfile({app,endpoint},token);await new Client(p,token).doctor();guard();
    await ctx.secrets.store(secretKey,token);await ctx.globalState.update(profileKey,p);definition=undefined;changed.fire();void vscode.window.showInformationMessage("PUL scoped runtime connected.");
  });
  command("disconnect",async()=>{definition=undefined;changed.fire();await ctx.secrets.delete(secretKey);await ctx.globalState.update(profileKey,undefined);});
  command("doctor",async()=>show(await (await client()).doctor()));
  command("search",async()=>{const c=await client();const op=await choose(c);if(op)await show(await c.describe(op));});
  command("describe",async()=>{const c=await client();const op=await choose(c);if(op)await show(await c.describe(op));});
  command("snippet",async()=>{const c=await client();const op=await choose(c);if(!op)return;const lang=await vscode.window.showQuickPick(["curl","python","typescript","go","mcp"]);if(!lang)return;const text=await c.snippet(op,lang);guard();const d=await vscode.workspace.openTextDocument({language:"plaintext",content:text});await vscode.window.showTextDocument(d,{preview:true});});
  command("run",async()=>{
    const c=await client();const op=await choose(c);if(!op)return;
    const connection=await vscode.window.showInputBox({prompt:"Named connection (blank for public read)"});if(connection===undefined)return;
    const raw=await vscode.window.showInputBox({prompt:"JSON input for this operation; do not enter credentials",value:"{}"});if(raw===undefined||raw.length>1<<20)return;
    const input=JSON.parse(raw);if(!input||typeof input!=="object"||Array.isArray(input))throw Error("Invalid JSON object.");
    const confirmed=await vscode.window.showWarningMessage("Submit "+op+" in live mode through PUL? Actual provider side effects may occur; PUL policy and approvals still apply.",{modal:true},"Submit");if(confirmed!=="Submit")return;guard();
    const result=await c.execute(op,connection,input,randomUUID());await show(result);
    if(result.status==="approval_required")void vscode.window.showInformationMessage("Pending operator approval. Use PUL: Pending approvals and a separate trusted operator shell.");
  });
  command("receipts",async()=>{const c=await client();const id=await vscode.window.showInputBox({prompt:"Receipt ID"});if(id)await show(await c.receipt(id));});
  command("approvals",async()=>{
    const c=await client(),pending=await c.approvals();const item=await vscode.window.showQuickPick(pending.map(x=>({label:x.approvalId,description:x.receiptId})));if(!item)return;
    await show(await c.receipt(item.description));
    void vscode.window.showInformationMessage("Review and approve only in a separate trusted operator shell: pul approve "+item.label+". Refresh the same receipt after the decision.");
  });
  command("validateConfig",async()=>{await vscode.window.showInformationMessage("Project configuration is operator-only. In a separate trusted shell run pul config validate <file>, then review plan before apply. This extension never applies workspace policy.");});
  command("configureMcp",async()=>{
    const c=await client();
    const exe=await vscode.window.showOpenDialog({canSelectMany:false,canSelectFiles:true,canSelectFolders:false,openLabel:"Select trusted installed PUL binary or clean launcher"});if(!exe?.length)return;
    const file=await vscode.window.showOpenDialog({canSelectMany:false,canSelectFiles:true,canSelectFolders:false,openLabel:"Select private app token file"});if(!file?.length)return;
    const binary=exe[0].fsPath,tokenPath=file[0].fsPath;
    if(exe[0].scheme!=="file"||file[0].scheme!=="file"||!path.isAbsolute(binary)||!path.isAbsolute(tokenPath))throw Error("Local absolute paths required.");
    const stat=await fs.lstat(tokenPath);if(!stat.isFile()||stat.size>4096||(process.platform!=="win32"&&(stat.mode&0o077)!==0))throw Error("Private regular token file required.");
    const token=(await fs.readFile(tokenPath,"utf8")).trim();if(token!==await ctx.secrets.get(secretKey))throw Error("Token file does not match connected application.");
    const bin=await fs.lstat(binary);if(!bin.isFile())throw Error("Regular executable required.");
    if(await vscode.window.showWarningMessage("Register this explicitly selected local PUL MCP executable for this session? Use a clean launcher if the IDE inherits credentials.",{modal:true},"Register")!=="Register")return;guard();
    definition=new vscode.McpStdioServerDefinition("PUL scoped local",binary,["mcp","serve","--app",c.profile.app,"--token-file",tokenPath,"--runtime",c.profile.endpoint],{},"0.1.0");changed.fire();
    void vscode.window.showInformationMessage("PUL MCP definition registered for this session. VS Code MCP trust and runtime permissions still apply.");
  });
}
export function deactivate(){}
