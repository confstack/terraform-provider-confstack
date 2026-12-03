package e2e_test

import (
	"fmt"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func scalarFidelityConfig(t *testing.T, layer string) string {
	t.Helper()
	dir := filepath.ToSlash(getFixturePath(t, "scalar_fidelity"))
	return fmt.Sprintf(`
provider "confstack" {}

data "confstack_layered_config" "test" {
  layers = [%q]
}
`, dir+"/"+layer)
}

func TestAccLayeredConfigDataSource_scalarFidelity(t *testing.T) {
	const ds = "data.confstack_layered_config.test"
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: scalarFidelityConfig(t, "values.yaml"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(ds, "config.release_date", "2026-12-02T00:00:00Z"),
					resource.TestCheckResourceAttr(ds, "config.big_id", "123456789012345678"),
					resource.TestCheckResourceAttr(ds, "config.version", "1.1"),
					resource.TestCheckResourceAttr(ds, "config.max", "18446744073709551615"),
					resource.TestCheckResourceAttr(ds, "flat_config.release_date", "2026-12-02T00:00:00Z"),
					resource.TestCheckResourceAttr(ds, "flat_config.big_id", "123456789012345678"),
					resource.TestCheckResourceAttr(ds, "flat_config.version", "1.1"),
					resource.TestCheckResourceAttr(ds, "flat_config.max", "18446744073709551615"),
				),
			},
			{
				Config:      scalarFidelityConfig(t, "nan.yaml"),
				ExpectError: regexp.MustCompile(`NaN is not supported`),
			},
		},
	})
}
