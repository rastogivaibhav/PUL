package server

import (
    "testing"
    "slices"
)

func TestF22ConditionalGrant(t *testing.T) {
    h := f05Setup(t, true)
    a,_ := h.st.GetApp("a")
    a.AllowedOperations = nil
    if err := h.st.UpsertApp(a); err != nil { t.Fatal(err) }
    const op = "repo.github.create_issue"
    const path = "/v1/apps/a/grant-approval/" + op
    input := map[string]any{"owner":"Example","repo":"Checkout","title":"fixture"}
    if h.call(path,"{}","app").Code == 200 { t.Fatal("app changed its policy") }
    h.run(t,op,"github:work","ungranted",input,403)
    if h.call(path,"{}","admin").Code != 200 { t.Fatal("grant failed") }
    updated,_ := h.st.GetApp("a")
    if updated.PolicyRevision != a.PolicyRevision+1 || !slices.Contains(updated.AllowedOperations,op) || !slices.Contains(updated.ApprovalRequired,op) { t.Fatal("partial grant") }
    missing := h.run(t,op,"","missing",input,403)
    if missing.ErrorCode != "approval_connection_required" || missing.ApprovalID != "" { t.Fatal("missing connection diagnostic") }
    pending := h.pending(t,"bound")
    if pending.ApprovalID == "" || pending.ProviderEffect != "not_attempted" || h.calls.Load()!=0 { t.Fatal("unexpected provider dispatch") }
    if h.call("/v1/apps/a/deny/"+op,"{}","admin").Code!=200 || h.call(path,"{}","admin").Code!=409 { t.Fatal("deny precedence") }
    h.run(t,op,"github:work","blocked",input,403)
}
