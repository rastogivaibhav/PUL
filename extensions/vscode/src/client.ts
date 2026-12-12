import * as http from "node:http";

export type Profile = { app: string; endpoint: string };
const appPattern = /^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$/;
const tokenPattern = /^pul_[a-f0-9]{64}$/;
const receiptPattern = /^rec_[0-9]{1,20}$/;
const approvalPattern = /^apr_pul_[a-f0-9]{64}$/;
const operationPattern = /^[a-z][a-z0-9_.-]{0,127}$/;
const statuses = new Set(["completed","approval_required","in_progress","failed","rejected","expired","cancelled","uncertain","simulated"]);
export function trustedLocal(trusted: boolean, remoteName: string | undefined, web: boolean): boolean {
  return trusted && !remoteName && !web;
}
export function validateProfile(p: Profile, token: string): Profile {
  if (!appPattern.test(p.app) || !tokenPattern.test(token)) throw Error("Invalid scoped application credential.");
  const url = new URL(p.endpoint);
  if (url.protocol !== "http:" || url.hostname !== "127.0.0.1" || url.username || url.password || url.pathname !== "/" || url.search || url.hash || !/^http:\/\/127\.0\.0\.1:[0-9]{1,5}\/?$/.test(p.endpoint)) throw Error("Explicit numeric loopback endpoint required.");
  return {app:p.app, endpoint:url.origin};
}
type Obj = Record<string, unknown>;
function obj(value: unknown): Obj { return value && typeof value === "object" && !Array.isArray(value) ? value as Obj : {}; }
export function project(value: unknown): Obj {
  const v=obj(value), rawStatus=String(v.status ?? v.executionStatus ?? "");
  const out: Obj={status:statuses.has(rawStatus)?rawStatus:"unknown"};
  for(const [key,pattern] of [["receiptId",receiptPattern],["id",receiptPattern],["approvalId",approvalPattern],["operation",operationPattern]] as const){
    if(typeof v[key]==="string"&&pattern.test(v[key] as string))out[key]=v[key];
  }
  if(["live","mock","replay","record"].includes(String(v.mode)))out.mode=v.mode;
  if(["not_attempted","attempted_unknown","confirmed_success","confirmed_failure","none_simulated"].includes(String(v.providerEffect)))out.providerEffect=v.providerEffect;
  return out;
}
export class Client {
  readonly profile: Profile;
  constructor(p: Profile, private readonly token: string){this.profile=validateProfile(p,token);}
  private request(method: string, path: string, payload?: unknown): Promise<{status:number,value:unknown}> {
    const body=payload===undefined?undefined:JSON.stringify(payload);
    if(body&&Buffer.byteLength(body)>1<<20)throw Error("Input too large.");
    const u=new URL(this.profile.endpoint);
    return new Promise((resolve,reject)=>{
      const req=http.request({hostname:"127.0.0.1",port:Number(u.port||80),path,method,agent:false,headers:{"Authorization":"Bearer "+this.token,"X-PUL-App":this.profile.app,"Content-Type":"application/json",...(body?{"Content-Length":Buffer.byteLength(body)}:{})}},res=>{
        const chunks:Buffer[]=[];let size=0;
        res.on("data",(chunk:Buffer)=>{size+=chunk.length;if(size>4<<20){res.destroy();reject(Error("Runtime response too large."));}else chunks.push(chunk);});
        res.on("error",()=>reject(Error("Runtime response unavailable; reconcile before retry.")));
        res.on("end",()=>{const status=res.statusCode||0;if(status<200||status>=300&&status!==400&&status!==403&&status!==409&&status!==422&&status!==503){reject(Error("Runtime rejected scoped request."));return;}try{resolve({status,value:JSON.parse(Buffer.concat(chunks).toString("utf8"))});}catch{reject(Error("Invalid runtime response; reconcile before retry."));}});
      });
      const timer=setTimeout(()=>req.destroy(Error("timeout")),90000);
      req.on("error",()=>reject(Error("Runtime outcome unavailable; reconcile before retry.")));
      req.on("close",()=>clearTimeout(timer));req.end(body);
    });
  }
  async doctor(){const r=await this.request("GET","/ready");if(r.status!==200)throw Error("Runtime not ready.");const ops=await this.operations();return {ready:true,operations:ops.length};}
  async operations():Promise<{name:string,description:string}[]>{
    const r=await this.request("GET","/v1/operations");if(r.status!==200||!Array.isArray(r.value))throw Error("Scoped discovery unavailable.");
    return r.value.map(obj).filter(v=>typeof v.name==="string"&&operationPattern.test(v.name)).map(v=>({name:v.name as string,description:typeof v.description==="string"?v.description.slice(0,500):""}));
  }
  async describe(op:string){if(!operationPattern.test(op))throw Error("Invalid operation.");const r=await this.request("GET","/v1/describe/"+encodeURIComponent(op));if(r.status!==200)throw Error("Operation unavailable.");const d=obj(r.value);return {operation:obj(d.operation).name,inputSchema:obj(d.operation).inputSchema,connectionRequirement:d.connectionRequirement};}
  async snippet(op:string,lang:string){if(!operationPattern.test(op)||!["curl","python","typescript","go","mcp"].includes(lang))throw Error("Invalid snippet.");const r=await this.request("GET","/v1/snippet/"+encodeURIComponent(op)+"?language="+lang);const v=obj(r.value);if(r.status!==200||typeof v.code!=="string"||v.code.length>100000||v.code.includes(this.token))throw Error("Snippet unavailable.");return v.code;}
  async execute(op:string,connection:string,input:Obj,key:string){
    if(!operationPattern.test(op)||!key||key.length>128)throw Error("Invalid execution.");
    const r=await this.request("POST","/v1/execute",{operation:op,connection,input,caller:{app:this.profile.app},mode:"live",idempotencyKey:key});
    return project(r.value);
  }
  async receipt(id:string){if(!receiptPattern.test(id))throw Error("Invalid receipt.");const r=await this.request("GET","/v1/receipts/"+id);if(r.status!==200)throw Error("Receipt unavailable.");return project(r.value);}
  async approvals(){
    const r=await this.request("GET","/v1/approvals?app="+encodeURIComponent(this.profile.app));
    if(r.status!==200||!Array.isArray(r.value))throw Error("Approvals unavailable.");
    return r.value.map(obj).filter(v=>v.app===this.profile.app&&v.status==="pending"&&typeof v.id==="string"&&approvalPattern.test(v.id)&&typeof v.receiptId==="string"&&receiptPattern.test(v.receiptId)).map(v=>({approvalId:String(v.id),receiptId:String(v.receiptId)}));
  }
}
