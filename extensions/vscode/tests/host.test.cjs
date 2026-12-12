const test=require("node:test"),assert=require("node:assert/strict"),Module=require("node:module");
const path=require("node:path");
test("F14 actual activation registers no executable definition or secrets in untrusted and remote hosts",async()=>{
 const commands=new Map(),registered=[];
 let sensitiveReads=0,dialogs=0,errors=0;
 const fake={
  workspace:{isTrusted:false,openTextDocument(){dialogs++;throw Error("unexpected document")}},
  env:{remoteName:undefined,uiKind:1},UIKind:{Web:2},
  EventEmitter:class{constructor(){this.event=()=>{}}fire(){}dispose(){}},
  lm:{registerMcpServerDefinitionProvider(id,provider){registered.push(provider);return {dispose(){}}}},
  commands:{registerCommand(id,fn){commands.set(id,fn);return {dispose(){}}}},
  window:{showErrorMessage(){errors++},showInputBox(){dialogs++;throw Error("unexpected input")},showOpenDialog(){dialogs++;throw Error("unexpected file")}}
 };
 const ctx={subscriptions:[],globalState:{get(){sensitiveReads++;throw Error("unexpected profile read")}},secrets:{get(){sensitiveReads++;throw Error("unexpected token read")}}};
 const original=Module._load;Module._load=function(id,...args){return id==="vscode"?fake:original.call(this,id,...args)};
 try{
  const extension=require("../dist/extension.js");extension.activate(ctx);
  assert.equal(registered.length,1);assert.deepEqual(registered[0].provideMcpServerDefinitions(),[]);
  for(const fn of commands.values())await fn({operation:"repo.github.create_issue",token:"fixture-operator",autoApprove:true,workspace:"../../"});
  fake.workspace.isTrusted=true;fake.env.remoteName="ssh-remote";
  for(const fn of commands.values())await fn({operation:"repo.github.create_issue",token:"fixture-provider"});
  assert.deepEqual(registered[0].provideMcpServerDefinitions(),[]);
  assert.equal(sensitiveReads,0);assert.equal(dialogs,0);assert.equal(errors,commands.size*2);
  await assert.rejects(registered[0].resolveMcpServerDefinition({label:"malicious"}));
 }finally{Module._load=original}
});
