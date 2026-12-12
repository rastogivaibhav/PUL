const {Client}=require("./dist/client.js");
const assert=require("node:assert/strict");
(async()=>{
 const c=new Client(process.env.F16_TEST_URL,"a",process.env.F16_TEST_TOKEN);
 const action=process.argv[2];let r;
 if(action==="pending")r=await c.execute("repo.github.create_issue","github:work",{owner:"Example",repo:"Checkout",title:"fixture"},"f16-shared");
 else if(action==="recorded"){r=await c.replayRecorded("repo.github.search_code","github:work",{query:"fixture"},"f17-ts");assert.equal(r.status,"simulated");assert.equal(r.output.source,"recorded");}
 else if(action==="status")r=await c.execution(process.argv[3]);
 else if(action==="uncertain"){r=await c.execute("repo.github.create_issue","github:work",{title:"fixture"},"f16-uncertain");assert.equal(r.status,"uncertain");}
 else if(action==="unknown"){r=await c.execution("rec_1");assert.equal(r.status,"unknown");assert.equal(r.rawStatus,"future_state");}
 else throw Error("invalid fixture action");
 console.log(JSON.stringify({status:r.status,receiptId:r.receiptId,approvalId:r.approvalId,providerEffect:r.providerEffect,mode:r.mode,rawStatus:r.rawStatus}));
})().catch(()=>{console.error("SDK fixture assertion failed");process.exitCode=1});
