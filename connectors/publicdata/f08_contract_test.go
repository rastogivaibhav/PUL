package publicdata
import("testing";"net/http";"github.com/vaibhav/pul/internal/connector";"github.com/vaibhav/pul/internal/contracttest")
func TestF08T01PublicDataContracts(t *testing.T){
 t.Setenv("PUL_CONNECTOR_COMPANIES_HOUSE_API_KEY","fixture-token")
 contracttest.Run(t,func(client *http.Client)connector.Connector{c:=New("ons",nil);c.client=client;return c},[]contracttest.Case{{Operation:"economics.ons.datasets",Method:"GET",Host:"api.beta.ons.gov.uk",Path:"/v1/datasets",Auth:"",Input:map[string]any{"offset":"10"},Query:map[string]string{"limit":"10","offset":"10"},Status:200,Body:"{\"items\":[]}"},
{Operation:"economics.ons.dataset",Method:"GET",Host:"api.beta.ons.gov.uk",Path:"/v1/datasets/cpih01",Auth:"",Input:map[string]any{"dataset_id":"cpih01"},Query:nil,Status:200,Body:"{\"id\":\"cpih01\"}"}})
contracttest.Run(t,func(client *http.Client)connector.Connector{c:=New("environment_agency",nil);c.client=client;return c},[]contracttest.Case{{Operation:"environment.ea.latest_readings",Method:"GET",Host:"environment.data.gov.uk",Path:"/flood-monitoring/id/stations/2200TH/readings",Auth:"",Input:map[string]any{"station_id":"2200TH"},Query:map[string]string{"latest":"","_limit":"20"},Status:200,Body:"{\"items\":[]}"}})
contracttest.Run(t,func(client *http.Client)connector.Connector{c:=New("companies_house",nil);c.client=client;return c},[]contracttest.Case{{Operation:"company.companies_house.profile",Method:"GET",Host:"api.company-information.service.gov.uk",Path:"/company/12345678",Auth:"Basic Zml4dHVyZS10b2tlbjo=",Input:map[string]any{"company_number":"12345678"},Query:nil,Status:200,Body:"{\"company_number\":\"12345678\"}"},
{Operation:"company.companies_house.search",Method:"GET",Host:"api.company-information.service.gov.uk",Path:"/search/companies",Auth:"Basic Zml4dHVyZS10b2tlbjo=",Input:map[string]any{"query":"A & B","offset":"10"},Query:map[string]string{"q":"A & B","items_per_page":"10","start_index":"10"},Status:200,Body:"{\"items\":[]}"}})
}
