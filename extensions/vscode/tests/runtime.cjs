// Runs against PUL's actual Go fixture runtime, not a simulated HTTP server.
const assert=require("node:assert/strict");
const {Client}=require("../dist/client.js");
(async()=>{
 const c=new Client({app:"a",endpoint:process.env.F14_TEST_URL},process.env.F14_TEST_TOKEN);
 if(process.argv[2]==="pending"){
  const d=await c.doctor();assert.equal(d.ready,true);
  const result=await c.execute("repo.github.create_issue","github:work",{owner:"Example",repo:"Checkout",title:"fixture"},"f14-key");
  assert.equal(result.status,"approval_required");assert.equal(result.providerEffect,"not_attempted");
  const pending=await c.approvals();assert.ok(pending.some(p=>p.approvalId===result.approvalId&&p.receiptId===result.receiptId));
  console.log(JSON.stringify(result));
 }else if(process.argv[2]==="refresh"){
  const result=await c.receipt(process.argv[3]);assert.equal(result.status,"completed");assert.equal(result.providerEffect,"confirmed_success");console.log(JSON.stringify(result));
 }else throw Error("unknown test phase");
})().catch(()=>{process.exitCode=1;console.error("PUL fixture integration assertion failed")});
