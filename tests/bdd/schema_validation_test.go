package bdd_test

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/confstack/terraform-provider-confstack/internal/domain"
	"github.com/confstack/terraform-provider-confstack/internal/usecase"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Schema Validation", func() {
	var (
		tmpDir   string
		resolver *usecase.Resolver
		err      error
		result   map[string]interface{}
	)

	layer := func(name string) string { return filepath.Join(tmpDir, "layers", name) }
	closedSchema := func() string { return filepath.Join(tmpDir, "schema.yaml") }

	violationsOf := func(err error) []domain.SchemaViolation {
		var ve *domain.SchemaValidationError
		ExpectWithOffset(1, errors.As(err, &ve)).To(BeTrue(), "expected SchemaValidationError, got %T: %v", err, err)
		return ve.Violations
	}

	BeforeEach(func() {
		resolver = newTestResolver()
		tmpDir = setupFixture("schema_validation")
	})

	AfterEach(func() {
		_ = os.RemoveAll(tmpDir)
	})

	Context("When a required key is supplied only by a later layer", func() {
		BeforeEach(func() {
			result, err = resolveConfig(resolver,
				[]string{layer("base.yaml"), layer("env.yaml")},
				domain.WithSchemaFile(closedSchema()))
		})

		It("validates the merged configuration, not each layer", func() {
			Expect(err).NotTo(HaveOccurred())
			Expect(result).To(HaveKeyWithValue("region", "eu-west-1"))
		})
	})

	Context("When layers use _templates and _inherit under a closed schema", func() {
		BeforeEach(func() {
			result, err = resolveConfig(resolver,
				[]string{layer("base.yaml"), layer("env.yaml"), layer("inherit.yaml")},
				domain.WithSchemaFile(closedSchema()))
		})

		It("does not expose the reserved keys to the schema", func() {
			Expect(err).NotTo(HaveOccurred())
			services := result["services"].(map[string]interface{})
			Expect(services["orders"]).To(HaveKeyWithValue("dlq", true))
		})
	})

	Context("When a secret satisfies a constraint its redacted placeholder would not", func() {
		BeforeEach(func() {
			result, err = resolveConfig(resolver,
				[]string{layer("base.yaml"), layer("env.yaml"), layer("secret-password.yaml")},
				domain.WithSchemaFile(closedSchema()),
				domain.WithSecrets(map[string]string{"DB_PASS": "correcthorsebattery"}))
		})

		It("validates the real secret value", func() {
			Expect(err).NotTo(HaveOccurred())
			Expect(result["db"]).To(HaveKeyWithValue("password", "(sensitive)"))
		})
	})

	Context("When a secret violates the schema", func() {
		BeforeEach(func() {
			_, err = resolveConfig(resolver,
				[]string{layer("base.yaml"), layer("env.yaml"), layer("secret-password.yaml")},
				domain.WithSchemaFile(closedSchema()),
				domain.WithSecrets(map[string]string{"DB_PASS": "hunter2!"}))
		})

		It("reports the violation without disclosing the secret", func() {
			violations := violationsOf(err)
			Expect(violations).To(ContainElement(HaveField("InstanceLocation", "/db/password")))
			Expect(err.Error()).NotTo(ContainSubstring("hunter2!"))
			Expect(err.Error()).To(ContainSubstring("(sensitive)"))
		})
	})

	Context("When a whole-value secret feeds an integer field", func() {
		BeforeEach(func() {
			_, err = resolveConfig(resolver,
				[]string{layer("base.yaml"), layer("env.yaml"), layer("secret-port.yaml")},
				domain.WithSchemaFile(closedSchema()),
				domain.WithSecrets(map[string]string{"DB_PORT": "5432"}))
		})

		It("rejects it, because secrets currently resolve as strings", func() {
			violations := violationsOf(err)
			Expect(violations).To(ContainElement(SatisfyAll(
				HaveField("InstanceLocation", "/db/port"),
				HaveField("Message", ContainSubstring("want integer")),
			)))
		})
	})

	Context("When a layer misspells a key", func() {
		It("is rejected by a closed object", func() {
			_, err = resolveConfig(resolver,
				[]string{layer("base.yaml"), layer("env.yaml"), layer("typo.yaml")},
				domain.WithSchemaFile(closedSchema()))
			violations := violationsOf(err)
			Expect(violations).To(ContainElement(SatisfyAll(
				HaveField("InstanceLocation", ""),
				HaveField("Message", ContainSubstring("regoin")),
			)))
		})

		It("is accepted by an open object", func() {
			result, err = resolveConfig(resolver,
				[]string{layer("typo.yaml")},
				domain.WithSchemaFile(filepath.Join(tmpDir, "open-schema.yaml")))
			Expect(err).NotTo(HaveOccurred())
			Expect(result).To(HaveKeyWithValue("regoin", "eu-west-1"))
		})
	})

	Context("When the configuration has several violations", func() {
		BeforeEach(func() {
			_, err = resolveConfig(resolver,
				[]string{layer("many-violations.yaml")},
				domain.WithSchemaFile(closedSchema()))
		})

		It("reports all of them in one error", func() {
			violations := violationsOf(err)
			Expect(violations).To(ContainElement(HaveField("Message", ContainSubstring("region"))))
			Expect(violations).To(ContainElement(HaveField("Message", ContainSubstring("colour"))))
			Expect(violations).To(ContainElement(SatisfyAll(
				HaveField("InstanceLocation", "/replicas"),
				HaveField("Message", ContainSubstring("want integer")),
			)))
		})
	})

	Context("When a layer has a date and the schema checks format date", func() {
		datesSchema := func() string { return filepath.Join(tmpDir, "dates-schema.yaml") }

		It("rejects an unquoted date when format is asserted, because it arrives as an RFC 3339 date-time", func() {
			_, err = resolveConfig(resolver,
				[]string{layer("date-unquoted.yaml")},
				domain.WithSchemaFile(datesSchema()),
				domain.WithSchemaFormatAssertion(true))
			Expect(violationsOf(err)).To(ContainElement(HaveField("InstanceLocation", "/release_date")))
		})

		It("accepts a quoted date when format is asserted", func() {
			result, err = resolveConfig(resolver,
				[]string{layer("date-quoted.yaml")},
				domain.WithSchemaFile(datesSchema()),
				domain.WithSchemaFormatAssertion(true))
			Expect(err).NotTo(HaveOccurred())
			Expect(result).To(HaveKeyWithValue("release_date", "2026-12-02"))
		})

		It("rejects an unquoted date under a draft-07 schema even without the flag", func() {
			_, err = resolveConfig(resolver,
				[]string{layer("date-unquoted.yaml")},
				domain.WithSchemaFile(filepath.Join(tmpDir, "dates-draft07-schema.yaml")))
			Expect(violationsOf(err)).To(ContainElement(HaveField("InstanceLocation", "/release_date")))
		})
	})

	Context("When the schema compares an unquoted date with const", func() {
		It("matches the same unquoted date in a layer", func() {
			result, err = resolveConfig(resolver,
				[]string{layer("date-unquoted.yaml")},
				domain.WithSchemaFile(filepath.Join(tmpDir, "dates-const-schema.yaml")))
			Expect(err).NotTo(HaveOccurred())
			Expect(result).To(HaveKeyWithValue("release_date", "2026-12-02T00:00:00Z"))
		})
	})

	Context("When the schema file is missing", func() {
		It("fails with a SchemaLoadError even when missing layers are skipped", func() {
			_, err = resolveConfig(resolver,
				[]string{layer("base.yaml")},
				domain.WithOnMissingLayer("skip"),
				domain.WithSchemaFile(filepath.Join(tmpDir, "nope.yaml")))
			var le *domain.SchemaLoadError
			Expect(errors.As(err, &le)).To(BeTrue(), "got %T: %v", err, err)
		})
	})
})
