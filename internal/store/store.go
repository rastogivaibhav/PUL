package store

import (
	"encoding/json"
 "context"
	"errors"
	"github.com/vaibhav/pul/internal/model"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

type State struct {
	Apps        map[string]model.App             `json:"apps"`
	Receipts    map[string]model.Receipt         `json:"receipts"`
	Approvals   map[string]model.ApprovalRequest `json:"approvals"`
	Idempotency map[string]string                `json:"idempotency"`
 Events []model.ReceiptEvent `json:"receiptEvents,omitempty"`
 ConfigEvents []model.ConfigEvent `json:"configEvents,omitempty"`
}
type Store struct {
	mu    sync.Mutex
	path  string
	state State
}

func New(path string) (*Store, error) {
	s := &Store{path: path, state: State{Apps:map[string]model.App{}, Receipts:map[string]model.Receipt{}, Approvals:map[string]model.ApprovalRequest{}, Idempotency:map[string]string{}}}
	if err:=os.MkdirAll(filepath.Dir(path),0700);err!=nil{return nil,err}
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, &s.state); err != nil { return nil, err }
	} else if !os.IsNotExist(err){return nil,err}
	if s.state.Apps == nil {
		s.state.Apps = map[string]model.App{}
	}
	if s.state.Receipts == nil {
		s.state.Receipts = map[string]model.Receipt{}
	}
	if s.state.Approvals == nil {
		s.state.Approvals = map[string]model.ApprovalRequest{}
	}
	// Rebuild the idempotency index from receipts on every load. Older PUL
	// releases stored idempotency keys globally, which allowed one app to
	// suppress another app's execution by reusing the same key. Rebuilding
	// preserves interrupted reservations; a restart cannot prove no effect.
	if err:=s.rebuildIdempotencyIndex();err!=nil{return nil,err}
	return s, nil
}

func idempotencyIndexKey(appID, key string) string {
	b, _ := json.Marshal([2]string{appID, key})
	return string(b)
}

func (s *Store) rebuildIdempotencyIndex() error {
 index:=map[string]string{}
 changed:=false
 for id,receipt:=range s.state.Receipts{
  if receipt.ExecutionStatus==model.ExecInProgress{receipt.ExecutionStatus=model.ExecUncertain;receipt.ProviderEffect="attempted_unknown";receipt.Error="interrupted execution; reconcile before retrying";s.state.Receipts[id]=receipt;s.state.Events=append(s.state.Events,model.EventFor(receipt));changed=true}
  if receipt.IdempotencyKey==""{continue}
  scoped:=idempotencyIndexKey(receipt.App,receipt.IdempotencyKey)
  if prior,exists:=index[scoped];exists&&prior!=receipt.ID{return errors.New("ambiguous legacy idempotency index")}
  index[scoped]=receipt.ID
 }
 // A dangling old reservation may represent a side effect. Refuse to open
 // rather than silently discard it and permit a duplicate.
 for key,id:=range s.state.Idempotency{if _,ok:=s.state.Receipts[id];!ok{return errors.New("dangling legacy reservation: reconcile before startup")};_ = key}
 s.state.Idempotency=index
 if changed{return s.save()};return nil
}
func (s *Store) save() error {
	b, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	f, err := os.OpenFile(tmp,os.O_WRONLY|os.O_CREATE|os.O_TRUNC,0600)
	if err!=nil{return err}
	if _,err=f.Write(b);err==nil{err=f.Sync()}
	if closeErr:=f.Close();err==nil{err=closeErr}
	if err!=nil{return err}
	if err=os.Rename(tmp,s.path);err!=nil{return err}
	// Sync directory metadata on platforms that support directory fsync.
	if d,openErr:=os.Open(filepath.Dir(s.path));openErr==nil{_ = d.Sync();_ = d.Close()}
	return nil
}
func (s *Store) CreateApp(a model.App) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.state.Apps[a.ID]; exists {
		return false, nil
	}
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now().UTC()
	}
	s.state.Apps[a.ID] = a
	if err := s.save(); err != nil {
		delete(s.state.Apps, a.ID)
		return false, err
	}
	return true, nil
}

func (s *Store) UpsertApp(a model.App) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now().UTC()
	}
	old, existed := s.state.Apps[a.ID]
	s.state.Apps[a.ID] = a
	if err := s.save(); err != nil {
		if existed { s.state.Apps[a.ID] = old } else { delete(s.state.Apps, a.ID) }
		return err
	}
	return nil
}
func (s *Store) GetApp(id string) (model.App, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.state.Apps[id]
	return a, ok
}
func (s *Store) ListApps() []model.App {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []model.App{}
	for _, a := range s.state.Apps {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
func (s *Store) SaveReceipt(r model.Receipt) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.IdempotencyKey!="" {if id,ok:=s.state.Idempotency[idempotencyIndexKey(r.App,r.IdempotencyKey)];ok&&id!=r.ID{return errors.New("idempotency key already bound")}}
	old, existed:=s.state.Receipts[r.ID]
 if !existed&&len(s.state.Receipts)>=model.EvidenceLimit(){return model.ErrEvidenceQuota}
 eventCount:=len(s.state.Events)
	s.applyReceipt(r)
	if err:=s.save();err!=nil{s.state.Events=s.state.Events[:eventCount];if existed{s.state.Receipts[r.ID]=old}else{delete(s.state.Receipts,r.ID)};if r.IdempotencyKey!=""&&!existed{delete(s.state.Idempotency,idempotencyIndexKey(r.App,r.IdempotencyKey))};return err}
	return nil
}
func (s *Store) applyReceipt(r model.Receipt) {
	s.state.Receipts[r.ID] = r
 s.state.Events=append(s.state.Events,model.EventFor(r))
	if r.IdempotencyKey != "" {
		s.state.Idempotency[idempotencyIndexKey(r.App, r.IdempotencyKey)] = r.ID
	}
}
func (s *Store) SaveApprovalAndReceipt(a model.ApprovalRequest,r model.Receipt)error{
 s.mu.Lock();defer s.mu.Unlock()
 if r.IdempotencyKey!=""{if id,ok:=s.state.Idempotency[idempotencyIndexKey(r.App,r.IdempotencyKey)];ok&&id!=r.ID{return errors.New("idempotency key already bound")}}
 oldA,hadA:=s.state.Approvals[a.ID];oldR,hadR:=s.state.Receipts[r.ID]
 if !hadR&&len(s.state.Receipts)>=model.EvidenceLimit(){return model.ErrEvidenceQuota}
 eventCount:=len(s.state.Events)
 s.state.Approvals[a.ID]=a;s.applyReceipt(r)
 if err:=s.save();err!=nil{
  s.state.Events=s.state.Events[:eventCount]
  if hadA{s.state.Approvals[a.ID]=oldA}else{delete(s.state.Approvals,a.ID)}
  if hadR{s.state.Receipts[r.ID]=oldR}else{delete(s.state.Receipts,r.ID);if r.IdempotencyKey!=""{delete(s.state.Idempotency,idempotencyIndexKey(r.App,r.IdempotencyKey))}}
  return err
 }
 return nil
}
func (s *Store) UpdateApprovalAndReceipt(a model.ApprovalRequest,r model.Receipt)error{return s.SaveApprovalAndReceipt(a,r)}
func (s *Store) GetReceipt(id string) (model.Receipt, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.state.Receipts[id]
	return r, ok
}

// ReserveIdempotency atomically claims an application-scoped idempotency
// key. When the key already exists it returns the prior receipt. If the prior
// execution is still running, a synthetic in-progress receipt is returned.
func (s *Store) ReserveIdempotency(appID, key, receiptID, operation, inputHash string) (model.Receipt, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	scoped := idempotencyIndexKey(appID, key)
	if existingID, exists := s.state.Idempotency[scoped]; exists {
		if receipt, ok := s.state.Receipts[existingID]; ok {
			return receipt, true, nil
		}
		return model.Receipt{ID: existingID, App: appID, IdempotencyKey: key, ExecutionStatus: model.ExecInProgress}, true, nil
	}
	if _,exists:=s.state.Receipts[receiptID];exists{return model.Receipt{},false,errors.New("receipt ID already reserved")}
	if len(s.state.Receipts)>=model.EvidenceLimit(){return model.Receipt{},false,model.ErrEvidenceQuota}
 eventCount:=len(s.state.Events)
 s.state.Idempotency[scoped] = receiptID
	s.state.Receipts[receiptID] = model.Receipt{
		ID:              receiptID,
		Timestamp:       time.Now().UTC(),
		App:             appID,
		Operation:       operation,
		ExecutionStatus: model.ExecInProgress,
		IdempotencyKey:  key,
		InputHash:       inputHash,
	}
	s.state.Events=append(s.state.Events,model.EventFor(s.state.Receipts[receiptID]))
 if err := s.save(); err != nil {
  s.state.Events=s.state.Events[:eventCount]
		delete(s.state.Idempotency, scoped)
		delete(s.state.Receipts, receiptID)
		return model.Receipt{}, false, err
	}
	return model.Receipt{}, false, nil
}

func (s *Store) ReceiptForIdempotency(appID, key string) (model.Receipt, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.state.Idempotency[idempotencyIndexKey(appID, key)]
	if !ok {
		return model.Receipt{}, false
	}
	r, ok := s.state.Receipts[id]
	return r, ok
}
func (s *Store) ListReceipts() []model.Receipt {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []model.Receipt{}
	for _, r := range s.state.Receipts {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Timestamp.After(out[j].Timestamp) })
	return out
}
func (s *Store) SaveApproval(a model.ApprovalRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.Approvals[a.ID] = a
	return s.save()
}
func (s *Store) GetApproval(id string) (model.ApprovalRequest, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.state.Approvals[id]
	return a, ok
}
func (s *Store) ListApprovals() []model.ApprovalRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []model.ApprovalRequest{}
	for _, a := range s.state.Approvals {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}
func (s *Store) DecideApproval(id, status, by string) (model.ApprovalRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.state.Approvals[id]
	if !ok {
		return model.ApprovalRequest{}, errors.New("approval not found")
	}
	if a.Status != "pending" {
		return a, errors.New("approval already decided")
	}
	now := time.Now().UTC()
	a.Status = status
	a.DecidedAt = &now
	a.DecisionBy = by
	old:=s.state.Approvals[id]
	s.state.Approvals[id] = a
	if err:=s.save();err!=nil{s.state.Approvals[id]=old;return a,err}
	return a,nil
}

func(s *Store) ClaimApproval(expected,next model.ApprovalRequest,r model.Receipt)error{
 s.mu.Lock();defer s.mu.Unlock()
 current,ok:=s.state.Approvals[expected.ID]
 if !ok||!model.ValidApprovalClaim(current,expected,next,r,time.Now().UTC()){return errors.New("approval claim rejected")}
 old,ok:=s.state.Receipts[r.ID];if !ok||old.ApprovalID!=expected.ID||old.ExecutionStatus!=model.ExecApprovalRequired{return errors.New("approval receipt unavailable")}
 if next.Status=="approved"&&(old.InputHash!=r.InputHash||old.PolicyVersion!=r.PolicyVersion||old.Connection!=r.Connection||old.IdempotencyKey!=r.IdempotencyKey){return errors.New("approval receipt binding mismatch")}
 if r.IdempotencyKey!=""&&s.state.Idempotency[idempotencyIndexKey(r.App,r.IdempotencyKey)]!=r.ID{return errors.New("approval idempotency binding mismatch")}
 eventCount:=len(s.state.Events)
 s.state.Approvals[next.ID]=next;s.applyReceipt(r)
 if err:=s.save();err!=nil{s.state.Events=s.state.Events[:eventCount];s.state.Approvals[current.ID]=current;s.state.Receipts[old.ID]=old;return err};return nil
}

func(s *Store) ReceiptEvents(id string)([]model.ReceiptEvent,error){
 s.mu.Lock();defer s.mu.Unlock()
 out:=[]model.ReceiptEvent{}
 for _,event:=range s.state.Events{if event.ReceiptID==id{out=append(out,event)}}
 return out,nil
}
func(s *Store) PruneReceipts(before time.Time)(int,error){
 s.mu.Lock();defer s.mu.Unlock()
 removed:=map[string]model.Receipt{}
 protected:=map[string]bool{};for _,a:=range s.state.Approvals{protected[a.ReceiptID]=true}
 for id,r:=range s.state.Receipts{if !protected[id]&&!model.RetainReceipt(r,before){removed[id]=r;delete(s.state.Receipts,id)}}
 oldEvents:=s.state.Events
 newEvents:=make([]model.ReceiptEvent,0,len(oldEvents))
 for _,e:=range oldEvents{if _,gone:=removed[e.ReceiptID];!gone{newEvents=append(newEvents,e)}}
 s.state.Events=newEvents
 if err:=s.save();err!=nil{for id,r:=range removed{s.state.Receipts[id]=r};s.state.Events=oldEvents;return 0,err}
 return len(removed),nil
}

func(s *Store) Readiness(ctx context.Context)error{
 if err:=ctx.Err();err!=nil{return err}
 s.mu.Lock();defer s.mu.Unlock()
 info,err:=os.Lstat(s.path)
 if os.IsNotExist(err)&&len(s.state.Apps)==0&&len(s.state.Receipts)==0&&len(s.state.Approvals)==0{return nil}
 if err!=nil{return err};if !info.Mode().IsRegular(){return errors.New("state unavailable")}
 file,err:=os.Open(s.path);if err!=nil{return err};return file.Close()
}

func(s *Store) ApplyConfig(change model.ConfigChange)(model.App,error){
 s.mu.Lock();defer s.mu.Unlock()
 old,ok:=s.state.Apps[change.AppID];if !ok{return model.App{},model.ErrStaleConfig}
 next,event,err:=model.ConfigTransition(old,change);if err!=nil{return model.App{},err}
 count:=len(s.state.ConfigEvents);s.state.Apps[next.ID]=next;s.state.ConfigEvents=append(s.state.ConfigEvents,event)
 if err=s.save();err!=nil{s.state.Apps[old.ID]=old;s.state.ConfigEvents=s.state.ConfigEvents[:count];return model.App{},err}
 return next,nil
}
func(s *Store) ConfigHistory(app string)([]model.ConfigEvent,error){
 s.mu.Lock();defer s.mu.Unlock()
 out:=[]model.ConfigEvent{};for _,e:=range s.state.ConfigEvents{if e.AppID==app{out=append(out,e)}};return out,nil
}
