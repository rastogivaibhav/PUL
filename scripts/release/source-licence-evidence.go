//go:build ignore

// Collect complete comment blocks, not truncated keyword snippets.
// This reports source evidence; it does not make licence decisions.
package main

import (
 "encoding/json"
 "fmt"
 "go/ast"
 "go/parser"
 "go/scanner"
 "go/token"
 "os"
 "regexp"
 "strings"
)

type input struct { Path string; Component string; Relative string; Header bool }
type notice struct { Line int; Text string }
type output struct { Component string; Path string; Notices []notice; Functions int; Variables int; Types int; Constants int; HeaderParsed bool }
var marker=regexp.MustCompile("(?i)copyright|spdx-license-identifier|general public license|licensed under|permission is hereby granted|redistribution and use|public domain|all rights reserved")
func main(){
 var files []input
 if err:=json.NewDecoder(os.Stdin).Decode(&files);err!=nil{panic(err)}
 enc:=json.NewEncoder(os.Stdout)
 total:=0
 for _,f:=range files{
  raw,err:=os.ReadFile(f.Path);if err!=nil{panic(err)}
  if len(raw)>64<<20{panic("source exceeds evidence bound")}
  fs:=token.NewFileSet();file:=fs.AddFile(f.Path,-1,len(raw))
  var scan scanner.Scanner
  scan.Init(file,raw,nil,scanner.ScanComments)
  row:=output{Component:f.Component,Path:f.Relative}
  var group []string
  first,last:=0,0
  flush:=func(){if len(group)==0{return};txt:=strings.Join(group,"\n");if marker.MatchString(txt){total+=len(txt);if total>32<<20{panic("comment evidence exceeds bound")};row.Notices=append(row.Notices,notice{first,txt})};group=nil}
  for {p,tok,literal:=scan.Scan();if tok==token.EOF{flush();break}
   if tok!=token.COMMENT{if tok!=token.SEMICOLON{flush()};continue}
   line:=file.Line(p)
   if len(group)>0&&line>last+1{flush()}
   if len(group)==0{first=line}
   group=append(group,literal);last=line+strings.Count(literal,"\n")
  }
  if scan.ErrorCount!=0{panic(fmt.Sprintf("lexical errors: %s",f.Relative))}
  if f.Header{
   a,err:=parser.ParseFile(token.NewFileSet(),f.Path,raw,0);if err!=nil{panic(err)}
   row.HeaderParsed=true
   for _,d:=range a.Decls{switch x:=d.(type){case *ast.FuncDecl:if x.Body!=nil{row.Functions++};case *ast.GenDecl:switch x.Tok{case token.VAR:row.Variables+=len(x.Specs);case token.TYPE:row.Types+=len(x.Specs);case token.CONST:row.Constants+=len(x.Specs)}}}
  }
  if err:=enc.Encode(row);err!=nil{panic(err)}
 }
}
