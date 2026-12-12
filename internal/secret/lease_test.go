package secret
import("os";"os/exec";"path/filepath";"runtime";"testing")
func TestF04VaultLeaseChild(t *testing.T){
 path:=os.Getenv("PUL_F04_LEASE_CHILD");if path==""{t.Skip("subprocess helper")}
 lease,err:=AcquireLease(path);if err!=nil{os.Exit(19)}
 // Abrupt exit with handle still held: OS must release the lock.
 _=lease;os.Exit(20)
}
func TestF04VaultLeaseAcrossProcesses(t *testing.T){
 if runtime.GOOS!="linux"&&runtime.GOOS!="darwin"&&runtime.GOOS!="windows"{t.Skip("unsupported")}
 path:=filepath.Join(t.TempDir(),"secrets.json")
 child:=func(want int){t.Helper();cmd:=exec.Command(os.Args[0],"-test.run=^TestF04VaultLeaseChild$");cmd.Env=append(os.Environ(),"PUL_F04_LEASE_CHILD="+path);err:=cmd.Run();e,ok:=err.(*exec.ExitError);if !ok||e.ExitCode()!=want{t.Fatalf("child exit %v want %d",err,want)}}
 lease,err:=AcquireLease(path);if err!=nil{t.Fatal(err)}
 child(19);lease.Close();child(20)
 other,err:=AcquireLease(path);if err!=nil{t.Fatal("crash did not release lock",err)};other.Close()
}
func TestF04RejectPublicVaultFiles(t *testing.T){
 if runtime.GOOS=="windows"{t.Skip("Unix mode test")}
 t.Setenv("PUL_SECRET_KEY","")
 path:=filepath.Join(t.TempDir(),"vault.json")
 if err:=os.WriteFile(path,[]byte("{}"),0644);err!=nil{t.Fatal(err)}
 if _,err:=NewEncryptedFileStore(path);err==nil{t.Fatal("public vault accepted")}
}
