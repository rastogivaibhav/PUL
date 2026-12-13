package connector

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/vaibhav/pul/internal/model"
)

type Connector interface {
	Provider() string
	Operations() []model.Operation
	Execute(ctx context.Context, req model.ExecutionRequest) (map[string]any, error)
	Health(ctx context.Context) error
}

type Registry struct {
	connectors  map[string]Connector
	operations  map[string]Connector
	definitions map[string]model.Operation
 collisions []string
}

func NewRegistry(cs ...Connector) *Registry {
	r := &Registry{connectors: map[string]Connector{}, operations: map[string]Connector{}, definitions: map[string]model.Operation{}}
	for _, c := range cs {
		r.Register(c)
	}
	return r
}
func (r *Registry) Register(c Connector) {
	// Native typed connectors are registered first. Imported catalogue packs may
	// add operations for the same provider, but must never replace the native
	// provider or a native operation implementation.
	if prior, exists := r.connectors[c.Provider()]; !exists || (catalogOnly(prior)&&!catalogOnly(c)) || (reviewedOnly(prior)&&!catalogOnly(c)&&!reviewedOnly(c)) {
		r.connectors[c.Provider()] = c
	}
	for _, op := range c.Operations() {
		if prior, exists := r.definitions[op.Name]; exists {
 r.collisions=append(r.collisions,op.Name)
 if op.ExecutionMode=="catalog_only"||prior.ExecutionMode!="catalog_only"&&!(prior.ReviewDigest!=""&&op.ReviewDigest==""){continue}
 }
		r.operations[op.Name] = c
		r.definitions[op.Name] = Describe(op)
	}
}
func (r *Registry) ConnectorForOperation(op string) (Connector, bool) {
	c, ok := r.operations[op]
	return c, ok
}
func (r *Registry) Connector(provider string) (Connector, bool) {
	c, ok := r.connectors[provider]
	return c, ok
}
func (r *Registry) Operations() []model.Operation {
	out := make([]model.Operation, 0, len(r.definitions))
	for _, op := range r.definitions {
		out = append(out, op)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
func (r *Registry) Providers() []string {
	out := []string{}
	for k := range r.connectors {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
func MustMatch(req model.ExecutionRequest, allowedPrefix string) error {
	if !strings.HasPrefix(req.Operation, allowedPrefix) {
		return fmt.Errorf("operation %s not handled by %s", req.Operation, allowedPrefix)
	}
	return nil
}
func Require(input map[string]any, keys ...string) error {
	for _, k := range keys {
		if _, ok := input[k]; !ok {
			return fmt.Errorf("missing required input: %s", k)
		}
	}
	return nil
}
func String(input map[string]any, key string) string {
	if v, ok := input[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func catalogOnly(c Connector)bool{if c==nil{return false};ops:=c.Operations();if len(ops)==0{return false};for _,op:=range ops{if op.ExecutionMode!="catalog_only"{return false}};return true}
func(r *Registry) Collisions()[]string{return append([]string(nil),r.collisions...)}

func reviewedOnly(c Connector)bool{if c==nil{return false};ops:=c.Operations();if len(ops)==0{return false};for _,op:=range ops{if op.ReviewDigest==""||op.ExecutionMode!="native"{return false}};return true}
