package server
import("net/http";"time";"github.com/vaibhav/pul/internal/telemetry")
func(s *Server) exportTelemetry(w http.ResponseWriter,r *http.Request){
 app,ok:=s.receiptScope(w,r);if !ok{return}
 write(w,200,telemetry.Export(s.telemetry.Snapshot(app,time.Now())))
}
