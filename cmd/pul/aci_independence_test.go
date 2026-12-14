package main

import (
 "context"
 "os"
 "path/filepath"
 "reflect"
 "testing"

 "github.com/vaibhav/pul/internal/model"
 "github.com/vaibhav/pul/internal/pack"
 "github.com/vaibhav/pul/internal/secret"
)

// Compare the actual registered operation contracts, not advertised provider counts.
func TestACIIndependence(t *testing.T) {
 dir, err := filepath.Abs("../../pul-integrations")
 if err != nil { t.Fatal(err) }
 if _,err:=os.Stat(dir);os.IsNotExist(err){
  t.Setenv("PUL_PACKS_DIR","")
  bare:=registry(secret.EnvStore{Prefix:"PUL_ACI_TEST_"})
  if len(bare.Providers())!=9{t.Fatal("unexpected native provider count")}
  t.Setenv("PUL_PACKS_DIR",dir)
  missing:=registry(secret.EnvStore{Prefix:"PUL_ACI_TEST_"})
  if !reflect.DeepEqual(bare.Operations(),missing.Operations()){t.Fatal("missing catalogue changed native registry")}
  return
 }
 manifests, err := pack.LoadDir(dir)
 if err != nil || len(manifests)==0 { t.Fatalf("baseline manifests unavailable: %v",err) }
 t.Setenv("PUL_PACKS_DIR", "")
 bare := registry(secret.EnvStore{Prefix:"PUL_ACI_TEST_"})
 t.Setenv("PUL_PACKS_DIR",dir)
 full := registry(secret.EnvStore{Prefix:"PUL_ACI_TEST_"})
 base := map[string]model.Operation{}
 for _, op := range bare.Operations() { base[op.Name]=op }
 imported, lost, catalog := 0,0,0
 for _, m := range manifests {
  c := pack.NewConnector(m)
  for _, op := range c.Operations() {
   imported++
   if op.ExecutionMode!="catalog_only" { t.Fatalf("unexpected imported mode: %s",op.Name) }
   if _,err:=c.Execute(context.Background(),model.ExecutionRequest{Operation:op.Name,Mode:"live"});err==nil {
    t.Fatalf("imported operation accepted live execution: %s",op.Name)
   }
  }
 }
 for _, op := range full.Operations() {
  if prior,ok:=base[op.Name];ok {
   if !reflect.DeepEqual(prior,op) { t.Errorf("native contract changed: %s",op.Name) }
   delete(base,op.Name)
  } else if op.ExecutionMode=="catalog_only" { catalog++ } else { lost++;t.Errorf("non-catalog operation lost: %s",op.Name) }
 }
 if len(base)!=0 { t.Errorf("native operations missing from full registry: %v",base) }
 t.Logf("providers_with=%d providers_without=%d packs=%d raw_imported_operations=%d catalog_only_removed=%d non_catalog_removed=%d collisions=%d",len(full.Providers()),len(bare.Providers()),len(manifests),imported,catalog,lost,len(full.Collisions()))
 // A missing catalogue directory must not silently remove a native contract.
 t.Setenv("PUL_PACKS_DIR",filepath.Join(t.TempDir(),"absent"))
 missing:=registry(secret.EnvStore{Prefix:"PUL_ACI_TEST_"})
 if !reflect.DeepEqual(bare.Operations(),missing.Operations()) {t.Fatal("missing catalogue changed core registry")}
}
