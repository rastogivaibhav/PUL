package main
import("os";"path/filepath";"testing";"io";"runtime")
func TestF02DefaultStoreAndNoFallback(t *testing.T){
 dir:=t.TempDir()
 t.Setenv("HOME",dir);t.Setenv("USERPROFILE",dir)
 t.Setenv("PUL_STATE",filepath.Join(dir,"legacy.json"))
 t.Setenv("PUL_STORE","");t.Setenv("PUL_DB_DRIVER","");t.Setenv("PUL_DB_DSN",filepath.Join(dir,"pul.sqlite"))
 st,mode,err:=openStore();if err!=nil||mode!="sql:sqlite"{t.Fatalf("mode=%s err=%v",mode,err)}
 st.(io.Closer).Close()
 if info,err:=os.Stat(filepath.Join(dir,"pul.sqlite"));err!=nil||(runtime.GOOS!="windows"&&info.Mode().Perm()!=0600){t.Fatal("DB missing or permissions unsafe")}
 if err:=os.WriteFile(dataPath(),[]byte(`{"apps":{},"receipts":{},"approvals":{},"idempotency":{}}`),0600);err!=nil{t.Fatal(err)}
 if st,_,err:=openStore();err==nil{st.(io.Closer).Close();t.Fatal("legacy state silently bypassed")}
 t.Setenv("PUL_STATE",filepath.Join(dir,"nonexistent.json"));t.Setenv("PUL_DB_DSN",dir)
 if _,_,err:=openStore();err==nil{t.Fatal("unusable DB silently fell back")}
}
