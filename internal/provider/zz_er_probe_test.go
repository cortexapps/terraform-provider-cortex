package provider_test

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func erProbeCall(t *testing.T, method, path, body string) {
	base := os.Getenv("CORTEX_API_URL")
	if base == "" {
		base = "https://api.getcortexapp.com"
	}
	req, _ := http.NewRequest(method, strings.TrimSuffix(base, "/")+path, bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer "+os.Getenv("CORTEX_API_TOKEN"))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Logf("PROBE %s %s: error %v", method, path, err)
		return
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if len(b) > 1500 {
		b = append(b[:1500], []byte("...")...)
	}
	t.Logf("PROBE %s %s -> %d %s", method, path, resp.StatusCode, b)
}

func TestAccZZEntityRelationshipProbe(t *testing.T) {
	if os.Getenv("ER_PROBE") != "1" {
		t.Skip("set ER_PROBE=1")
	}
	dest := "/api/v1/catalog/" + erSourceTag + "/relationships/" + erRelTypeTag + "/destinations"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: testAccEntityRelationshipDepsConfig(),
			Check: func(*terraform.State) error {
				for _, tag := range []string{erSourceTag, erDestTag1, erDestTag2} {
					erProbeCall(t, "GET", "/api/v1/catalog/"+tag, "")
				}
				erProbeCall(t, "GET", "/api/v1/relationship-types/"+erRelTypeTag, "")
				erProbeCall(t, "GET", dest, "")
				erProbeCall(t, "PUT", dest, `{"destinations":["`+erDestTag1+`","`+erDestTag2+`"]}`)
				for i := 0; i < 4; i++ {
					erProbeCall(t, "GET", dest, "")
					time.Sleep(5 * time.Second)
				}
				erProbeCall(t, "PUT", dest, `{"destinations":[]}`)
				return nil
			},
		}},
	})
}
