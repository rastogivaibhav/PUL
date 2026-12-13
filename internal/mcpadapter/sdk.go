package mcpadapter

import (
 "context"
 "encoding/json"
 "io"
 "log/slog"
 "github.com/vaibhav/pul/internal/model"
 "github.com/modelcontextprotocol/go-sdk/mcp"
 "github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

const receiptTool="pul_receipt"
const discoverTool="pul_discover"

// SDK owns framing, negotiation, JSON-RPC dispatch and cancellation. Middleware
// refreshes the scoped registry on each list; no stale static tool registration.
func (a *Adapter) Server() *mcp.Server {return a.serverForSession("",false)}
func (a *Adapter) statelessServer() *mcp.Server {return a.serverForSession("",true)}
func (a *Adapter) serverForSession(id string,legacy bool) *mcp.Server {
 // A random advisory link, never the SDK session ID or any credential.
 copyAdapter:=*a;copyAdapter.correlation=model.GenerateToken()[4:36];a=&copyAdapter
 options:=&mcp.ServerOptions{
  Logger:slog.New(slog.NewTextHandler(io.Discard,nil)),
  SupportedProtocolVersions:[]string{"2026-07-28","2025-11-25"},
  Capabilities:&mcp.ServerCapabilities{Tools:&mcp.ToolCapabilities{}},
  SetCacheable:func(_ context.Context,_ mcp.Request,c *mcp.Cacheable){c.TTLMs=0;c.CacheScope="private"},
 }
 if legacy{options.SupportedProtocolVersions=[]string{"2025-11-25"};options.GetSessionID=func()string{return id};if id==""{options.SupportedProtocolVersions=[]string{"2026-07-28"}}}
 s:=mcp.NewServer(&mcp.Implementation{Name:"pul",Version:"v1-dev"},options)
 s.AddReceivingMiddleware(func(next mcp.MethodHandler)mcp.MethodHandler{
  return func(ctx context.Context,method string,req mcp.Request)(mcp.Result,error){
   switch method{
   case "tools/list":
    p,_:=req.GetParams().(*mcp.ListToolsParams)
    if p!=nil&&p.Cursor!=""{return nil,invalidParams()}
    tools,err:=a.tools(ctx);if err!=nil{return nil,unavailable()}
    return &mcp.ListToolsResult{Tools:tools,Cacheable:mcp.Cacheable{TTLMs:0,CacheScope:"private"}},nil
   case "tools/call":
    p,ok:=req.GetParams().(*mcp.CallToolParamsRaw)
    if !ok||p==nil||p.Name==""||p.RequestState!=""||len(p.InputResponses)!=0{return nil,invalidParams()}
    if p.Name==receiptTool||p.Name==discoverTool{
     data,err:=strictObject(p.Arguments);if err!=nil{return content(fail("invalid_arguments")),nil}
     if p.Name==receiptTool{
      id,ok:=data["receiptId"].(string);if len(data)!=1||!ok{return content(fail("invalid_arguments")),nil}
      res,err:=a.Receipt(ctx,id);if err!=nil{return content(fail("receipt_unavailable")),nil};return content(res),nil
     }
     if len(data)!=0{return content(fail("invalid_arguments")),nil}
     tools,err:=a.List(ctx);if err!=nil{return content(fail("scope_unavailable")),nil}
     return content(map[string]any{"status":"completed","tools":tools}),nil
    }
    res:=a.Call(ctx,p.Name,p.Arguments)
    if res.ErrorCode=="unknown_or_forbidden_tool"{return nil,invalidParams()}
    return content(res),nil
   default:return next(ctx,method,req)
   }
  }
 })
 return s
}
func invalidParams()error{return &jsonrpc.Error{Code:jsonrpc.CodeInvalidParams,Message:"invalid request parameters or unknown tool"}}
func unavailable()error{return &jsonrpc.Error{Code:jsonrpc.CodeInternalError,Message:"scoped runtime unavailable"}}
func (a *Adapter) tools(ctx context.Context)([]*mcp.Tool,error){
 entries,err:=a.List(ctx);if err!=nil{return nil,err}
 out:=make([]*mcp.Tool,0,len(entries)+2)
 for _,t:=range entries{out=append(out,&mcp.Tool{Name:t.Name,Description:t.Operation+" — "+t.Description,InputSchema:t.InputSchema})}
 out=append(out,&mcp.Tool{Name:discoverTool,Description:"List currently granted operations and their input schemas.",InputSchema:map[string]any{"type":"object","properties":map[string]any{},"additionalProperties":false}},&mcp.Tool{Name:receiptTool,Description:"Retrieve a redacted receipt owned by the bound application. Cannot approve or dispatch.",InputSchema:map[string]any{"type":"object","properties":map[string]any{"receiptId":map[string]any{"type":"string","pattern":receiptID.String()}},"required":[]string{"receiptId"},"additionalProperties":false}})
 return out,nil
}
func content(v any)*mcp.CallToolResult{
 raw,err:=json.Marshal(v);if err!=nil||len(raw)>maxRequest{v=fail("result_too_large");raw,_=json.Marshal(v)}
 out:=&mcp.CallToolResult{StructuredContent:v,Content:[]mcp.Content{&mcp.TextContent{Text:string(raw)}}}
 if r,ok:=v.(Result);ok{out.IsError=r.IsError}
 return out
}
func (a *Adapter) Serve(ctx context.Context)error{
 if _,err:=a.List(ctx);err!=nil{return err}
 return a.Server().Run(ctx,&mcp.StdioTransport{MaxLineLength:maxRequest})
}
