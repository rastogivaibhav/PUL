const test=require("node:test"),assert=require("node:assert/strict"),http=require("node:http");
const {trustedLocal,validateProfile,project,Client}=require("../dist/client.js");
const token="pul_"+"a".repeat(64);
test("F14 trust and remote fail closed",()=>{
 assert.equal(trustedLocal(false,undefined,false),false);assert.equal(trustedLocal(true,"ssh-remote",false),false);assert.equal(trustedLocal(true,undefined,true),false);assert.equal(trustedLocal(true,undefined,false),true);
 for(const endpoint of ["https://127.0.0.1:8080","http://localhost:8080","http://example.com:8080","http://127.0.0.1:8080/path","http://user@127.0.0.1:8080","http://127.0.0.1:8080?x=1"])assert.throws(()=>validateProfile({app:"a",endpoint},token));
 assert.throws(()=>validateProfile({app:"a",endpoint:"http://127.0.0.1:8080"},"fixture-provider-secret"));
});
test("F14 projection refuses arbitrary data and unknown status",()=>{
 const result=project({status:"completed",receiptId:"rec_123",output:{token},error:"fixture-secret",approvalId:"fixture-secret"});
 assert.deepEqual(result,{status:"completed",receiptId:"rec_123"});
 assert.deepEqual(project({status:"future-status",mode:"fixture-secret",id:"fixture-secret"}),{status:"unknown"});
});
test("F14 scoped HTTP, approval status, receipt refresh and no redirects",async()=>{
 let calls=0;
 const server=http.createServer((req,res)=>{
  assert.equal(req.headers.authorization,"Bearer "+token);assert.equal(req.headers["x-pul-app"],"a");assert.equal(req.headers["x-pul-admin-token"],undefined);
  res.setHeader("Content-Type","application/json");
  if(req.url==="/v1/execute"){calls++;res.statusCode=202;res.end(JSON.stringify({status:"approval_required",receiptId:"rec_123",providerEffect:"not_attempted",output:{secret:token}}));}
  else if(req.url==="/v1/receipts/rec_123")res.end(JSON.stringify({id:"rec_123",executionStatus:"completed",providerEffect:"confirmed_success",output:{secret:token}}));
  else{res.statusCode=302;res.setHeader("Location","http://127.0.0.1:1/");res.end("{}");}
 });
 await new Promise(r=>server.listen(0,"127.0.0.1",r));
 try{const c=new Client({app:"a",endpoint:"http://127.0.0.1:"+server.address().port},token);const p=await c.execute("repo.github.create_issue","github:work",{title:"fixture"},"k");assert.equal(p.status,"approval_required");assert.equal(p.receiptId,"rec_123");assert.equal((await c.receipt(p.receiptId)).status,"completed");assert.equal(calls,1);await assert.rejects(c.operations());await assert.rejects(c.receipt("../apps"));}finally{await new Promise(r=>server.close(r));}
});
