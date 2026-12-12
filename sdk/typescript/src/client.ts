import * as http from "node:http";
export type Status="completed"|"approval_required"|"in_progress"|"failed"|"rejected"|"expired"|"cancelled"|"uncertain"|"simulated"|"unknown";
const known=new Set(["completed","approval_required","in_progress","failed","rejected","expired","cancelled","uncertain","simulated"]);
export type Result={status:Status;rawStatus:string;receiptId?:string;approvalId?:string;providerEffect?:string;mode?:string;httpStatus:number;output?:Obj};
type Obj=Record<string,unknown>;
export function resultFrom(value:unknown,httpStatus:number):Result{
 if(!value||typeof value!=="object"||Array.isArray(value))throw Error("invalid result");
 const v=value as Obj,raw=typeof v.status==="string"?v.status:typeof v.executionStatus==="string"?v.executionStatus:"unknown";
 const str=(x:unknown)=>typeof x==="string"?x:undefined;
 return {status:(known.has(raw)?raw:"unknown") as Status,rawStatus:raw,receiptId:str(v.receiptId??v.id),approvalId:str(v.approvalId),providerEffect:str(v.providerEffect),mode:str(v.mode),httpStatus,output:v.output&&typeof v.output==="object"&&!Array.isArray(v.output)?v.output as Obj:undefined};
}
export class Client{
 private port:number;
 constructor(endpoint:string,private app:string,private token:string){
  const m=/^http:\/\/127\.0\.0\.1:([0-9]{1,5})\/?$/.exec(endpoint);
  if(!m||Number(m[1])<1||Number(m[1])>65535||! /^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$/.test(app)||! /^pul_[a-f0-9]{64}$/.test(token))throw Error("explicit loopback and scoped app token required");
  this.port=Number(m[1]);
 }
 private request(method:string,path:string,payload?:unknown,signal?:AbortSignal):Promise<{status:number;value:unknown}>{
  const body=payload===undefined?undefined:JSON.stringify(payload);if(body&&Buffer.byteLength(body)>1<<20)throw Error("input too large");
  return new Promise((resolve,reject)=>{
   const req=http.request({hostname:"127.0.0.1",port:this.port,method,path,agent:false,signal,headers:{"Authorization":"Bearer "+this.token,"X-PUL-App":this.app,"Content-Type":"application/json",...(body?{"Content-Length":Buffer.byteLength(body)}:{})}},res=>{
    const chunks:Buffer[]=[];let size=0;
    res.on("data",(chunk:Buffer)=>{size+=chunk.length;if(size>4<<20){res.destroy();reject(Error("runtime response too large"));}else chunks.push(chunk);});
    res.on("error",()=>reject(Error("runtime outcome unavailable; reconcile before retry")));
    res.on("end",()=>{const status=res.statusCode||0;if(status>=300&&status<400){reject(Error("redirect refused"));return;}try{resolve({status,value:JSON.parse(Buffer.concat(chunks).toString())});}catch{reject(Error("runtime outcome unavailable; reconcile before retry"));}});
   });const timer=setTimeout(()=>req.destroy(Error("timeout")),30000);
   req.on("error",()=>reject(Error("runtime outcome unavailable; reconcile before retry")));req.on("close",()=>clearTimeout(timer));req.end(body);
  });
 }
 async execute(operation:string,connection:string,input:Obj,idempotencyKey:string,signal?:AbortSignal):Promise<Result>{
  if(!/^[a-z][a-z0-9_.-]{0,127}$/.test(operation)||!input||Array.isArray(input)||!idempotencyKey||idempotencyKey.length>128)throw Error("invalid execution");
  const r=await this.request("POST","/v1/execute",{operation,connection,input,mode:"live",idempotencyKey},signal);return resultFrom(r.value,r.status);
 }
 private async status(path:string,id:string,signal?:AbortSignal){if(!/^rec_[0-9]{1,20}$/.test(id))throw Error("invalid ID");const r=await this.request("GET",path+id,undefined,signal);if(r.status!==200)throw Error("execution unavailable");return resultFrom(r.value,r.status);}
 async cancel(id:string,signal?:AbortSignal){if(!/^rec_[0-9]{1,20}$/.test(id))throw Error("invalid ID");const r=await this.request("POST","/v1/executions/"+id+"/cancel",{},signal);return resultFrom(r.value,r.status);}
 execution(id:string,signal?:AbortSignal){return this.status("/v1/executions/",id,signal);}
 receipt(id:string,signal?:AbortSignal){return this.status("/v1/receipts/",id,signal);}
 async search(query:string,pageToken="",limit=25,signal?:AbortSignal){if(!Number.isInteger(limit)||limit<1||limit>100)throw Error("invalid limit");const q=new URLSearchParams({q:query,pageToken,limit:String(limit)});const r=await this.request("GET","/v1/search?"+q,undefined,signal);if(r.status!==200)throw Error("search unavailable");return r.value;}
 async replayRecorded(operation:string,connection:string,input:Obj,idempotencyKey:string,signal?:AbortSignal):Promise<Result>{
  if(!/^[a-z][a-z0-9_.-]{0,127}$/.test(operation)||!connection||!input||Array.isArray(input)||!idempotencyKey||idempotencyKey.length>128)throw Error("invalid replay");
  const r=await this.request("POST","/v1/execute",{operation,connection,input,mode:"replay",fixtureNamespace:"recorded",idempotencyKey},signal);return resultFrom(r.value,r.status);
 }
}
