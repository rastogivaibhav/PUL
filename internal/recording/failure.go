package recording
import(
 "context"
 "errors"
 "github.com/vaibhav/pul/internal/connector"
)
// Only typed observations; transport failures and arbitrary messages are ambiguous.
func ClassifyFailure(err error)string{
 if errors.Is(err,context.DeadlineExceeded){return "timeout"}
 var p *connector.ProviderError
 if errors.As(err,&p)&&p!=nil{
  if p.Code=="malformed_response"&&p.HTTPStatus>=200&&p.HTTPStatus<300{return "malformed_response"}
  if p.Code=="rate_limited"&&p.HTTPStatus==429{return "rate_limited"}
  if p.Code=="provider_unavailable"&&p.HTTPStatus>=500&&p.HTTPStatus<=599{return "provider_error"}
 }
 return ""
}
