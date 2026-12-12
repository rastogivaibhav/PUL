//go:build !linux && !darwin && !windows
package secret
import("os";"errors")
func lockFile(*os.File)error{return errors.New("vault lease unsupported on this OS")}
