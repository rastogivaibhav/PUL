package connector

import(
 "context"
 "errors"
 "fmt"
 "time"
)

var ErrCredentialsMissing=errors.New("credential_missing")
type ProviderError struct{Provider,Code string;HTTPStatus int}
func(e *ProviderError) Error()string{
 if e.Code=="rate_limited"{return e.Provider+" rate limit exceeded"}
 return fmt.Sprintf("%s provider %s (HTTP %d)",e.Provider,e.Code,e.HTTPStatus)
}
func HTTPError(provider string,status int)error{
 code:="request_failed"
 switch status{case 401:code="authentication_failed";case 403:code="permission_denied";case 429:code="rate_limited";default:if status>=500{code="provider_unavailable"}}
 return &ProviderError{provider,code,status}
}
func TransportError(provider string)error{return &ProviderError{provider,"transport_failed",0}}
// Never retry writes, explicit rate limits, or cancelled requests. Retry only
// bounded read attempts chosen by the adapter; no sleep after final attempt.
func WaitRetry(ctx context.Context,attempt,retries int,delay time.Duration)bool{
 if attempt>=retries||ctx.Err()!=nil{return false}
 timer:=time.NewTimer(delay);defer timer.Stop()
 select{case <-ctx.Done():return false;case <-timer.C:return true}
}

// MalformedResponse records only the fixed classification, not provider data.
func MalformedResponse(provider string,status int)error{return &ProviderError{provider,"malformed_response",status}}
