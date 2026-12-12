package model
import("errors";"time")
var ErrStaleConfig=errors.New("stale configuration plan")
type ConfigChange struct{
 AppID string
 ExpectedRevision uint64
 ExpectedStateDigest string
 Project,Profile,PlanDigest string
 Rules []PolicyRule
 Locks map[string]string
}
type ConfigEvent struct{
 AppID string `json:"appId"`
 Project string `json:"project"`
 Profile string `json:"profile"`
 PreviousRevision uint64 `json:"previousRevision"`
 Revision uint64 `json:"revision"`
 PlanDigest string `json:"planDigest"`
 Timestamp time.Time `json:"timestamp"`
}
func ConfigTransition(old App,c ConfigChange)(App,ConfigEvent,error){
 if old.ID!=c.AppID||old.Status!="active"||old.Environment!="local"||old.PolicyRevision!=c.ExpectedRevision||Digest(old)!=c.ExpectedStateDigest||old.PolicyRevision==^uint64(0){return App{},ConfigEvent{},ErrStaleConfig}
 if c.Rules==nil||c.Locks==nil||c.PlanDigest==""||c.Project==""||c.Profile==""{return App{},ConfigEvent{},errors.New("invalid configuration change")}
 next:=old;next.PolicyRevision++;next.ConfigProject=c.Project;next.ConfigProfile=c.Profile;next.ConnectorLocks=c.Locks;next.PolicyRules=c.Rules
 next.AllowedOperations=[]string{};next.DeniedOperations=[]string{};next.ApprovalRequired=[]string{}
 event:=ConfigEvent{old.ID,c.Project,c.Profile,old.PolicyRevision,next.PolicyRevision,c.PlanDigest,time.Now().UTC()}
 return next,event,nil
}
