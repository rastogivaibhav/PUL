package server

import "testing"

func TestF19CollectorExportEvidenceComparison(t *testing.T){
 expected:=[]byte(`{"resourceSpans":[{"scopeSpans":[{"spans":[{"name":"pul.execution","traceId":"0123456789abcdef0123456789abcdef","spanId":"0123456789abcdef","kind":1,"startTimeUnixNano":"100","endTimeUnixNano":"200","attributes":[{"key":"pul.stage","value":{"stringValue":"execution"}}]}]}]}]}`)
 valid:=[]byte(`{"resourceSpans":[{"scopeSpans":[{"spans":[{"name":"pul.execution","traceId":"0123456789abcdef0123456789abcdef","spanId":"0123456789abcdef","kind":1,"startTimeUnixNano":"100","endTimeUnixNano":"200","attributes":[{"key":"pul.stage","value":{"stringValue":"execution"}}],"status":{},"droppedAttributesCount":0}]}]}]}`)
 if e:=compareCollectorExport(expected,valid);e!=nil{t.Fatal("valid roundtrip rejected",e)}
 for _,bad:=range [][]byte{
  []byte(`{"resourceSpans":[]}`),
  []byte(`{"resourceSpans":[{"scopeSpans":[{"spans":[] }]}]}`),
  []byte(`{"resourceSpans":[{"scopeSpans":[{"spans":[{"name":"pul.execution","traceId":"0123456789abcdef0123456789abcdef","spanId":"0123456789abcdef","kind":1,"startTimeUnixNano":"100","endTimeUnixNano":"200","attributes":[{"key":"pul.stage","value":{"stringValue":"execution"}}],"unexpected":"fixture-provider-secret"}]}]}]}`),
  []byte(`{"resourceSpans":[{"scopeSpans":[{"spans":[{"name":"pul.execution","traceId":"0123456789abcdef0123456789abcdef","spanId":"0123456789abcdef","kind":1,"startTimeUnixNano":"100","endTimeUnixNano":"201","attributes":[{"key":"pul.stage","value":{"stringValue":"execution"}}]}]}]}]}`),
 }{if compareCollectorExport(expected,bad)==nil{t.Fatal("missing, altered or additional evidence accepted")}}
}
