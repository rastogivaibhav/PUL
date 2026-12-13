package server

import (
 "strconv"
 "sync/atomic"
)

// A process-wide allocator preserves the existing decimal receipt ID format
// but never relies on wall-clock resolution or monotonic wall-clock time.
// The stored receipt timestamps, not its opaque ID, describe execution time.
type receiptSequence struct{last atomic.Uint64}

func(s *receiptSequence)next(unixNano int64)string{
 candidate:=uint64(max(unixNano,1))
 for{
  previous:=s.last.Load()
  value:=candidate
  if value<=previous{value=previous+1}
  if s.last.CompareAndSwap(previous,value){return "rec_"+strconv.FormatUint(value,10)}
 }
}

var executionReceiptIDs receiptSequence
