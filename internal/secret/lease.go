package secret

import (
 "errors"
 "os"
 "path/filepath"
 "runtime"
)

// AcquireLease protects the vault/key directory from a second supported PUL
// process. Keep the handle open until exit. The OS releases it on a crash.
// A lock file is never deleted, so competing processes cannot lock new inodes.
func AcquireLease(vaultPath string)(*os.File,error){
 abs,err:=filepath.Abs(vaultPath);if err!=nil{return nil,err}
 dir:=filepath.Dir(abs)
 if err=os.MkdirAll(dir,0700);err!=nil{return nil,err}
 dir,err=filepath.EvalSymlinks(dir);if err!=nil{return nil,err}
 info,err:=os.Stat(dir);if err!=nil{return nil,err}
 if runtime.GOOS!="windows"&&info.Mode().Perm()&0022!=0{return nil,errors.New("credential directory is writable by other users")}
 path:=filepath.Join(dir,".pul-vault.lock")
 if err:=privateRegularFile(path);err!=nil{return nil,err}
 f,err:=os.OpenFile(path,os.O_RDWR|os.O_CREATE,0600);if err!=nil{return nil,err}
 if err:=lockFile(f);err!=nil{f.Close();return nil,errors.New("credential vault already in use or lock unavailable; stop other PUL processes")}
 return f,nil
}
