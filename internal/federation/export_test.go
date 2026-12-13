package federation
import "net/http"
// Install a controlled transport only in the test build. Production never
// exposes this injection point or bypasses the guarded outbound client.
func SetF21TestClient(n *Node, client func(string)*http.Client){n.client=client}
