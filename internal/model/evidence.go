package model

import (
 "errors"
 "os"
 "strconv"
 "time"
)

var ErrEvidenceQuota=errors.New("execution evidence quota reached")

// Logical receipt count limit, not a disk-space guarantee. Existing
// receipts can always be finalized even when admission is full.
func EvidenceLimit()int{
 if raw:=os.Getenv("PUL_RECEIPT_LIMIT");raw!=""{n,err:=strconv.Atoi(raw);if err!=nil||n<1||n>100000{return 0};return n}
 return 2000
}
type ReceiptEvent struct{
 ReceiptID string `json:"receiptId"`
 Status ExecutionStatus `json:"status"`
 Timestamp time.Time `json:"timestamp"`
}
func EventFor(r Receipt)ReceiptEvent{return ReceiptEvent{ReceiptID:r.ID,Status:r.ExecutionStatus,Timestamp:time.Now().UTC()}}
// Do not delete idempotency reservations, pending approvals, or unknown
// outcomes. An operator must reconcile these instead of recycling keys.
func RetainReceipt(r Receipt,before time.Time)bool{
 if r.IdempotencyKey!=""||r.ApprovalID!=""||r.Timestamp.IsZero()||!r.Timestamp.Before(before)||r.ProviderEffect=="attempted_unknown"{return true}
 switch r.ExecutionStatus{
 case ExecCompleted,ExecFailed,ExecRejected,ExecExpired,ExecCancelled,ExecSimulated:return false
 default:return true
 }
}
