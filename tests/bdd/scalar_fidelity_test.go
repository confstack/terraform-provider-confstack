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

var _ = Describe("Scalar Fidelity", func() {
	var (
		tmpDir   string
		resolver *usecase.Resolver
	)

	layer := func(name string) string { return filepath.Join(tmpDir, name) }

	BeforeEach(func() {
		resolver = newTestResolver()
		tmpDir = setupFixture("scalar_fidelity")
	})

	AfterEach(func() {
		_ = os.RemoveAll(tmpDir)
	})

	Context("When a layer has an unquoted date as a value and as a key", func() {
		It("turns both into RFC 3339 strings", func() {
			result, err := resolveConfig(resolver, []string{layer("dates.yaml")})
			Expect(err).NotTo(HaveOccurred())
			Expect(result).To(HaveKeyWithValue("release_date", "2026-12-02T00:00:00Z"))
			Expect(result["releases"]).To(HaveKeyWithValue("2026-12-02T00:00:00Z", "v1.4.0"))
		})
	})

	Context("When a template variable inserts a date", func() {
		It("turns it into an RFC 3339 string", func() {
			result, err := resolveConfig(resolver, []string{layer("var-date.yaml")},
				domain.WithVariables(map[string]string{"RELEASE": "2026-12-02"}))
			Expect(err).NotTo(HaveOccurred())
			Expect(result).To(HaveKeyWithValue("release_date", "2026-12-02T00:00:00Z"))
		})
	})

	Context("When a layer contains NaN", func() {
		It("fails with a ParseError naming the layer", func() {
			_, err := resolveConfig(resolver, []string{layer("nan.yaml")})
			var pe *domain.ParseError
			Expect(errors.As(err, &pe)).To(BeTrue(), "got %T: %v", err, err)
			Expect(pe.FilePath).To(Equal(layer("nan.yaml")))
			Expect(pe.Detail).To(Equal("NaN is not supported"))
		})
	})
})
