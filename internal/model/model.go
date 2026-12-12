package model

import (
	"crypto/rand"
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
	ExecInProgress       ExecutionStatus = "in_progress"
	ExecUncertain ExecutionStatus = "uncertain"
	ExecSimulated ExecutionStatus = "simulated"
)

type App struct {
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
	Input          map[string]any `json:"input,omitempty"`
	IdempotencyKey string         `json:"idempotencyKey,omitempty"`
	Status         string         `json:"status"`
	CreatedAt      time.Time      `json:"createdAt"`
	DecidedAt      *time.Time     `json:"decidedAt,omitempty"`
	DecisionBy     string         `json:"decisionBy,omitempty"`
}

type Receipt struct {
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
 b,_:=json.Marshal([]any{"pul-request-v1",req.Caller.App,req.Operation,version,req.Connection,req.Environment,req.Mode,req.Input})
 sum:=sha256.Sum256(b);return "pul-request-v1:"+hex.EncodeToString(sum[:])
}
