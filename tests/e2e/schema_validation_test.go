package e2e_test

import (
	"fmt"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// schemaValidationConfig renders a data source over the schema_validation fixture.
// extra is inserted verbatim into the data source block.
func schemaValidationConfig(t *testing.T, layers []string, extra string) string {
	t.Helper()
	dir := filepath.ToSlash(getFixturePath(t, "schema_validation"))
	hclLayers := ""
	for _, l := range layers {
		hclLayers += fmt.Sprintf("    %q,\n", dir+"/layers/"+l)
	}
	return fmt.Sprintf(`
provider "confstack" {}

data "confstack_layered_config" "test" {
  layers = [
%s  ]
  schema_file = %q
  %s
}
`, hclLayers, dir+"/schema.yaml", extra)
}

func TestAccSchemaValidation_passes(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: schemaValidationConfig(t, []string{"base.yaml"}, ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.confstack_layered_config.test", "config.region", "eu-west-1"),
					resource.TestCheckResourceAttr("data.confstack_layered_config.test", "config.network.vpc_cidr", "10.0.0.1"),
				),
			},
		},
	})
}

func TestAccSchemaValidation_violation(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      schemaValidationConfig(t, []string{"typo.yaml"}, ""),
				ExpectError: regexp.MustCompile(`(?s)Configuration does not match schema.*regoin`),
			},
		},
	})
}

func TestAccSchemaValidation_missingSchemaIgnoresOnMissingLayer(t *testing.T) {
	dir := filepath.ToSlash(getFixturePath(t, "schema_validation"))
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "confstack" {}

data "confstack_layered_config" "test" {
  layers           = [%q]
  on_missing_layer = "skip"
  schema_file      = %q
}
`, dir+"/layers/base.yaml", dir+"/missing-schema.yaml"),
				ExpectError: regexp.MustCompile(`Invalid JSON Schema`),
			},
		},
	})
}

func TestAccSchemaValidation_formatAssertion(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				// format is annotation-only by default.
				Config: schemaValidationConfig(t, []string{"bad-ip.yaml"}, ""),
				Check:  resource.TestCheckResourceAttr("data.confstack_layered_config.test", "config.network.vpc_cidr", "not-an-ip"),
			},
			{
				Config:      schemaValidationConfig(t, []string{"bad-ip.yaml"}, "schema_format_assertion = true"),
				ExpectError: regexp.MustCompile(`(?s)Configuration does not match schema.*/network/vpc_cidr`),
			},
		},
	})
}
