package openapigen
import(
 "encoding/json"
 "strings"
 "testing"
)
const yamlFixture=`openapi: 3.0.3
servers:
  - url: https://api.example.com
paths:
  /items:
    post:
      operationId: createItem
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: '#/components/schemas/Item'
      responses:
        '201':
          description: ok
components:
  schemas:
    Item:
      type: object
      properties:
        name:
          type: string
      required: [name]
`
func TestF20BoundedYAMLAndLocalReferences(t *testing.T){
 m,e:=Generate([]byte(yamlFixture),"fixture");if e!=nil{t.Fatal(e)}
 b,_:=json.Marshal(m);if !strings.Contains(string(b),`"name":{"type":"string"}`){t.Fatal("local reference not expanded")}
 for _,raw:=range []string{
  strings.Replace(yamlFixture,"#/components/schemas/Item","https://api.example.com/schema",1),
  strings.Replace(yamlFixture,"#/components/schemas/Item","../schema.json",1),
  strings.Replace(yamlFixture,"#/components/schemas/Item","#/components/schemas/Missing",1),
  strings.Replace(yamlFixture,"type: string","$ref: '#/components/schemas/Item'",1),
  strings.Replace(yamlFixture,"type: string","type: string\n          type: integer",1),
  strings.Replace(yamlFixture,"type: string","type: &anchor string",1),
  yamlFixture+"\n---\nopenapi: 3.0.3\n",
 }{if _,e:=Generate([]byte(raw),"fixture");e==nil{t.Fatal("unsafe YAML/reference accepted")}}
}
