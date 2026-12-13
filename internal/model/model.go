package model

import (
	"crypto/rand"
 "bytes"
 "reflect"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
)

type RiskLevel string

const (
	RiskRead          RiskLevel = "read"
	RiskWrite         RiskLevel = "write"
	RiskExternalWrite RiskLevel = "external_write"
	RiskDestructive   RiskLevel = "destructive"
	RiskAdmin         RiskLevel = "admin"
)

type ApprovalMode string

const (
	ApprovalNone     ApprovalMode = "none"
	ApprovalRequired ApprovalMode = "required"
	ApprovalAlways   ApprovalMode = "always"
)

type ExecutionStatus string

const (
	ExecCompleted        ExecutionStatus = "completed"
	ExecFailed           ExecutionStatus = "failed"
	ExecApprovalRequired ExecutionStatus = "approval_required"
	ExecRejected         ExecutionStatus = "rejected"
	ExecExpired ExecutionStatus = "expired"
	ExecCancelled ExecutionStatus = "cancelled"
	ExecInProgress       ExecutionStatus = "in_progress"
	ExecUncertain ExecutionStatus = "uncertain"
	ExecSimulated ExecutionStatus = "simulated"
)

type App struct {
 ConfigProject string `json:"configProject,omitempty"`
 ConfigProfile string `json:"configProfile,omitempty"`
 ConnectorLocks map[string]string `json:"connectorLocks"`
 PolicyRules []PolicyRule `json:"policyRules"`
 PolicyRevision uint64 `json:"policyRevision,omitempty"`
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	Environment       string    `json:"environment"`
	Status            string    `json:"status"`
	TokenHash         string    `json:"tokenHash,omitempty"`
	AllowedOperations []string  `json:"allowedOperations"`
	DeniedOperations  []string  `json:"deniedOperations"`
	ApprovalRequired  []string  `json:"approvalRequired"`
	CreatedAt         time.Time `json:"createdAt"`
}

type ConnectorDef struct {
	Provider  string    `json:"provider"`
	Name      string    `json:"name"`
	Status    string    `json:"status"`
	AuthType  string    `json:"authType"`
	CreatedAt time.Time `json:"createdAt"`
}

type Operation struct {
 ReviewDigest string `json:"reviewDigest,omitempty"`
 Version string `json:"version,omitempty"`
 Maturity string `json:"maturity,omitempty"`
 ExecutionMode string `json:"executionMode,omitempty"`
 InputSchema map[string]any `json:"inputSchema,omitempty"`
 Retry string `json:"retry,omitempty"`
 AllowedHosts []string `json:"allowedHosts,omitempty"`
 AuthSchemes []string `json:"authSchemes,omitempty"`
	Name            string       `json:"name"`
	Domain          string       `json:"domain"`
	Provider        string       `json:"provider"`
	Verb            string       `json:"verb"`
	Risk            RiskLevel    `json:"risk"`
	ApprovalDefault ApprovalMode `json:"approvalDefault"`
	Description     string       `json:"description"`
	RequiredInput   []string     `json:"requiredInput,omitempty"`
}

type Caller struct {
	App   string `json:"app"`
	Agent string `json:"agent,omitempty"`
	User  string `json:"user,omitempty"`
}

type ExecutionRequest struct {
 FederationProof json.RawMessage `json:"federationProof,omitempty"`
 FixtureNamespace string `json:"fixtureNamespace,omitempty"`
	Connection string `json:"connection,omitempty"`
	Mode string `json:"mode,omitempty"`
	Environment string `json:"environment,omitempty"`
	OperationVersion string `json:"operationVersion,omitempty"`
	Operation      string         `json:"operation"`
	Input          map[string]any `json:"input"`
	Caller         Caller         `json:"caller"`
	IdempotencyKey string         `json:"idempotencyKey,omitempty"`
}

type ExecutionResult struct {
 ErrorCode string `json:"errorCode,omitempty"`
	ProviderEffect string `json:"providerEffect,omitempty"`
	Mode string `json:"mode,omitempty"`
	ExecutionID string `json:"executionId,omitempty"`
	Status     ExecutionStatus `json:"status"`
	ReceiptID  string          `json:"receiptId"`
	ApprovalID string          `json:"approvalId,omitempty"`
	Output     map[string]any  `json:"output,omitempty"`
	Error      string          `json:"error,omitempty"`
}

type PolicyDecision struct {
	Decision         string `json:"decision"`
	Reason           string `json:"reason"`
	ApprovalRequired bool   `json:"approvalRequired"`
}

type ApprovalRequest struct {
 FederationProof json.RawMessage `json:"federationProof,omitempty"`
 RequestDigest string `json:"requestDigest,omitempty"`
 PolicyVersion string `json:"policyVersion,omitempty"`
 ConnectorVersion string `json:"connectorVersion,omitempty"`
 ConnectionVersion string `json:"connectionVersion,omitempty"`
 ExpiresAt time.Time `json:"expiresAt,omitempty"`
	Connection string `json:"connection,omitempty"`
	Mode string `json:"mode,omitempty"`
	Environment string `json:"environment,omitempty"`
	OperationVersion string `json:"operationVersion,omitempty"`
	ID             string         `json:"id"`
	ReceiptID      string         `json:"receiptId"`
	Operation      string         `json:"operation"`
	App            string         `json:"app"`
	Agent          string         `json:"agent,omitempty"`
	User           string         `json:"user,omitempty"`
	Input          map[string]any `json:"input"`
	IdempotencyKey string         `json:"idempotencyKey,omitempty"`
	Status         string         `json:"status"`
	CreatedAt      time.Time      `json:"createdAt"`
	DecidedAt      *time.Time     `json:"decidedAt,omitempty"`
	DecisionBy     string         `json:"decisionBy,omitempty"`
}

type Receipt struct {
 FederationDigest string `json:"federationDigest,omitempty"`
 FederationEnvelope json.RawMessage `json:"federationEnvelope,omitempty"`
 ExecutionAttestation json.RawMessage `json:"executionAttestation,omitempty"`
 ExecutionHistory []json.RawMessage `json:"executionHistory,omitempty"`
 SchemaVersion int `json:"schemaVersion,omitempty"`
 ConnectorVersion string `json:"connectorVersion,omitempty"`
 CreatedAt time.Time `json:"createdAt,omitempty"`
 ErrorCode string `json:"errorCode,omitempty"`
 PolicyVersion string `json:"policyVersion,omitempty"`
	ProviderEffect string `json:"providerEffect,omitempty"`
	Mode string `json:"mode,omitempty"`
	ApprovalID string `json:"approvalId,omitempty"`
	Connection string `json:"connection,omitempty"`
	ID              string          `json:"id"`
	Timestamp       time.Time       `json:"timestamp"`
	App             string          `json:"app"`
	Agent           string          `json:"agent,omitempty"`
	User            string          `json:"user,omitempty"`
	Operation       string          `json:"operation"`
	Risk            RiskLevel       `json:"risk"`
	PolicyDecision  string          `json:"policyDecision"`
	PolicyReason    string          `json:"policyReason"`
	ApprovalStatus  string          `json:"approvalStatus"`
	ExecutionStatus ExecutionStatus `json:"executionStatus"`
	IdempotencyKey  string          `json:"idempotencyKey,omitempty"`
	InputHash       string          `json:"inputHash"`
	OutputSummary   string          `json:"outputSummary,omitempty"`
	Error           string          `json:"error,omitempty"`
	DurationMs      int64           `json:"durationMs"`
}

func HashInput(input map[string]any) string {
	b, _ := json.Marshal(input)
	sum := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func GenerateToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return "pul_" + hex.EncodeToString(b)
}

func BearerToken(header string) string {
	if header == "" {
		return ""
	}
	parts := strings.SplitN(header, " ", 2)
	if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
		return strings.TrimSpace(parts[1])
	}
	return strings.TrimSpace(header)
}

type AppRegistrationResponse struct {
	App   App    `json:"app"`
	Token string `json:"token,omitempty"`
	Note  string `json:"note,omitempty"`
}

// Fingerprint binds the decoded request, authenticated app and explicit operation version.
// Legacy hashes never authorize a fresh dispatch. JSON encoding sorts map keys.
func RequestFingerprint(req ExecutionRequest) string {
 version:=req.OperationVersion;if version==""{version="legacy-v1"}
 fields:=[]any{"pul-request-v1",req.Caller.App,req.Operation,version,req.Connection,req.Environment,req.Mode,req.Input}
 if req.FixtureNamespace!=""{fields=append(fields,req.FixtureNamespace)}
 if len(req.FederationProof)!=0{fields=append(fields,"pul-federation-proof-v1",Digest(req.FederationProof))}
 b,_:=json.Marshal(fields)
 sum:=sha256.Sum256(b);return "pul-request-v1:"+hex.EncodeToString(sum[:])
}

// PolicyRule uses exact matches only. Nil PolicyRules preserves legacy grants;
// a non-nil set is authoritative (including an empty deny-all set).
type PolicyRule struct {
 Effect string `json:"effect"`
 Operation string `json:"operation"`
 Connection string `json:"connection,omitempty"`
 Environment string `json:"environment,omitempty"`
 Resources map[string]string `json:"resources,omitempty"`
}
func(a ApprovalRequest) Request()ExecutionRequest{return ExecutionRequest{FederationProof:a.FederationProof,Operation:a.Operation,Input:a.Input,Caller:Caller{App:a.App},IdempotencyKey:a.IdempotencyKey,Connection:a.Connection,Mode:a.Mode,Environment:a.Environment,OperationVersion:a.OperationVersion}}
func Digest(v any)string{b,err:=json.Marshal(v);if err!=nil{return ""};sum:=sha256.Sum256(b);return "sha256:"+hex.EncodeToString(sum[:])}
func(a ApprovalRequest) Binding()string{return Digest([]any{"pul-approval-v1",a.ID,a.ReceiptID,RequestFingerprint(a.Request()),a.IdempotencyKey,a.PolicyVersion,a.ConnectorVersion,a.ConnectionVersion,a.ExpiresAt})}
// Claim validation is repeated within each repository's atomic transaction.
func ValidApprovalClaim(current,expected,next ApprovalRequest,r Receipt,now time.Time)bool{
 if current.Status!="pending"||Digest(current)!=Digest(expected)||current.ID!=next.ID||current.ReceiptID!=r.ID||current.Binding()!=next.Binding()||r.App!=current.App||r.Operation!=current.Operation||r.ApprovalID!=current.ID{return false}
 switch next.Status{
 case "approved":return current.RequestDigest!=""&&current.RequestDigest==current.Binding()&&now.Before(current.ExpiresAt)&&r.InputHash==RequestFingerprint(current.Request())&&r.PolicyVersion==current.PolicyVersion&&r.Connection==current.Connection&&r.IdempotencyKey==current.IdempotencyKey&&r.ExecutionStatus==ExecInProgress&&r.ProviderEffect=="attempted_unknown"
 case "expired":return r.ExecutionStatus==ExecExpired&&r.ProviderEffect=="not_attempted"
 case "rejected":return r.ExecutionStatus==ExecRejected&&r.ProviderEffect=="not_attempted"
 case "cancelled":return r.ExecutionStatus==ExecCancelled&&r.ProviderEffect=="not_attempted"
 default:return false
 }
}

func(r *PolicyRule)UnmarshalJSON(raw []byte)error{
 var fields map[string]json.RawMessage
 if err:=json.Unmarshal(raw,&fields);err!=nil{return err}
 for k:=range fields{switch k{case "effect","operation","connection","environment","resources":default:return &json.UnmarshalTypeError{Value:"unknown policy field",Type:reflect.TypeOf(PolicyRule{})}}}
 type wire PolicyRule
 d:=json.NewDecoder(bytes.NewReader(raw));d.DisallowUnknownFields()
 var v wire;if err:=d.Decode(&v);err!=nil{return err};*r=PolicyRule(v);return nil
}
