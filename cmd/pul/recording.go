package main
import("encoding/json";"io";"os";"github.com/vaibhav/pul/internal/recording")
func recordingCmd(args []string){
 if len(args)!=3||args[0]!="drift"{cliFailure("usage: pul recording drift <baseline-schema.json> <observed-schema.json>",2)}
 read:=func(path string)[]byte{f,err:=os.Open(path);if err!=nil{cliFailure("schema unavailable",2)};defer f.Close();info,err:=f.Stat();if err!=nil||!info.Mode().IsRegular()||info.Size()>1<<20{cliFailure("invalid schema file",2)};raw,err:=io.ReadAll(io.LimitReader(f,(1<<20)+1));if err!=nil||len(raw)>1<<20{cliFailure("invalid schema file",2)};return raw}
 result,err:=recording.CompareSchemas(read(args[1]),read(args[2]));if err!=nil{cliFailure("invalid schema",2)}
 json.NewEncoder(os.Stdout).Encode(result);if result.Breaking{os.Exit(5)}
}
