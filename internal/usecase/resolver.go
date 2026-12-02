package usecase

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/confstack/terraform-provider-confstack/internal/domain"
	portout "github.com/confstack/terraform-provider-confstack/internal/port/output"
	"github.com/google/uuid"
)

type resolvedLayer struct {
	path    string
	literal bool
}

// Resolver implements port/input.ConfigResolver. It orchestrates the full resolution pipeline.
type Resolver struct {
	reader     portout.FileReader
	parser     portout.YAMLParser
	tmplEngine portout.TemplateEngine
	logger     portout.Logger
	expander   portout.PathExpander
	validator  portout.SchemaValidator
}

// NewResolver creates a new Resolver with all required output adapters injected.
func NewResolver(
	reader portout.FileReader,
	parser portout.YAMLParser,
	tmplEngine portout.TemplateEngine,
	logger portout.Logger,
	expander portout.PathExpander,
	validator portout.SchemaValidator,
) *Resolver {
	return &Resolver{
		reader:     reader,
		parser:     parser,
		tmplEngine: tmplEngine,
		logger:     logger,
		expander:   expander,
		validator:  validator,
	}
}

// Resolve runs the full configuration resolution pipeline.
func (r *Resolver) Resolve(ctx context.Context, req domain.ResolveRequest) (*domain.ResolveResult, error) {
	r.logger.Debug(ctx, "starting config resolution", map[string]any{
		"layers": len(req.Layers),
	})

	// Use a single nonce per Resolve call to prevent cross-run sentinel collisions.
	nonce := uuid.New().String()

	// Step 0: Expand glob patterns in req.Layers to concrete file paths.
	var expandedLayers []resolvedLayer
	for _, entry := range req.Layers {
		path, literal := domain.ParseLayerEntry(entry)
		if literal || !domain.IsGlobPattern(path) {
			expandedLayers = append(expandedLayers, resolvedLayer{path: path, literal: true})
			continue
		}
		matches, err := r.expander.Expand(ctx, path)
		if err != nil {
			return nil, fmt.Errorf("expanding glob %q: %w", path, err)
		}
		if len(matches) == 0 {
			switch req.OnMissingLayer {
			case "error":
				return nil, &domain.NoGlobMatchError{Pattern: path}
			case "warn":
				r.logger.Debug(ctx, "glob matched no files, skipping (on_missing_layer=warn)",
					map[string]any{"pattern": path})
			case "skip":
				r.logger.Debug(ctx, "glob matched no files, skipping (on_missing_layer=skip)",
					map[string]any{"pattern": path})
			default:
				return nil, fmt.Errorf("unexpected on_missing_layer value %q", req.OnMissingLayer)
			}
			continue
		}
		for _, match := range matches {
			expandedLayers = append(expandedLayers, resolvedLayer{path: match, literal: true})
		}
	}

	// Step 1: Load and process each layer in order (index 0 = lowest priority).
	var files []domain.DiscoveredFile
	fileData := make(map[string][]map[string]any)
	allSentinels := make(map[string]string)
	var loadedLayers []string

	for i, layer := range expandedLayers {
		layerPath := layer.path
		exists, err := layerExists(ctx, r.expander, layer)
		if err != nil {
			return nil, fmt.Errorf("checking layer %q: %w", layerPath, err)
		}
		if !exists {
			switch req.OnMissingLayer {
			case "error":
				return nil, &domain.LayerNotFoundError{LayerPath: layerPath}
			case "warn":
				r.logger.Debug(ctx, "layer not found, skipping (on_missing_layer=warn)",
					map[string]any{"layer": layerPath})
				continue
			case "skip":
				r.logger.Debug(ctx, "layer not found, skipping (on_missing_layer=skip)",
					map[string]any{"layer": layerPath})
				continue
			default:
				// NewResolveRequest validates this; should be unreachable.
				return nil, fmt.Errorf("unexpected on_missing_layer value %q", req.OnMissingLayer)
			}
		}

		raw, err := r.reader.Read(ctx, layerPath)
		if err != nil {
			return nil, fmt.Errorf("reading layer %q: %w", layerPath, err)
		}

		processed, fileSentinels, err := r.tmplEngine.Process(ctx, raw, layerPath, req, nonce)
		if err != nil {
			return nil, fmt.Errorf("templating layer %q: %w", layerPath, err)
		}
		for k, v := range fileSentinels {
			allSentinels[k] = v
		}

		docs, err := r.parser.ParseMultiDoc(ctx, processed, layerPath)
		if err != nil {
			return nil, fmt.Errorf("parsing layer %q: %w", layerPath, err)
		}

		file := domain.DiscoveredFile{Path: layerPath, Priority: i}
		files = append(files, file)
		fileData[layerPath] = docs
		loadedLayers = append(loadedLayers, layerPath)

		r.logger.Debug(ctx, "loaded layer", map[string]any{
			"layer":    layerPath,
			"priority": i,
			"docs":     len(docs),
		})
	}

	r.logger.Debug(ctx, "layers loaded", map[string]any{"count": len(loadedLayers)})

	// Step 2: Deep merge all files in priority order.
	merged, err := domain.MergeAll(files, fileData)
	if err != nil {
		return nil, fmt.Errorf("deep merge: %w", err)
	}

	r.logger.Trace(ctx, "post-merge tree", map[string]any{"keys": len(merged)})

	// Step 3: Resolve inheritance (_templates / _inherit).
	inherited, err := domain.ResolveInheritance(merged, req.TemplatesKey, req.InheritKey)
	if err != nil {
		return nil, fmt.Errorf("inheritance resolution: %w", err)
	}

	r.logger.Trace(ctx, "post-inheritance tree", map[string]any{"keys": len(inherited)})

	// Step 4: Strip reserved keys (_templates, _inherit).
	cleaned := domain.StripReservedKeys(inherited, req.TemplatesKey, req.InheritKey)

	// Step 5: Resolve secrets (sentinels → real values or redacted values).
	redacted, full, secretPaths, err := domain.ResolveSecrets(cleaned, allSentinels)
	if err != nil {
		return nil, fmt.Errorf("secret resolution: %w", err)
	}

	// Step 6: Validate the unredacted tree against the JSON Schema, when one is supplied.
	if req.SchemaFile != "" {
		if err := r.validateSchema(ctx, req, full, allSentinels); err != nil {
			return nil, err
		}
	}

	// Step 7: Flatten redacted output to dot-delimited keys.
	flatOutput := domain.Flatten(redacted, req.FlatSeparator)

	return &domain.ResolveResult{
		Output:          redacted,
		SensitiveOutput: full,
		FlatOutput:      flatOutput,
		LoadedLayers:    loadedLayers,
		SecretPaths:     secretPaths,
	}, nil
}

// validateSchema validates the full (unredacted) tree so secrets are checked by their real values,
// then redacts every secret value from the violation messages before they leave the use case.
func (r *Resolver) validateSchema(ctx context.Context, req domain.ResolveRequest, full map[string]any, sentinels map[string]string) error {
	r.logger.Debug(ctx, "validating configuration against schema", map[string]any{
		"schema_file":      req.SchemaFile,
		"format_assertion": req.SchemaFormatAssertion,
	})
	err := r.validator.Validate(ctx, domain.SchemaValidationRequest{
		SchemaFile:   req.SchemaFile,
		AssertFormat: req.SchemaFormatAssertion,
		Instance:     full,
	})
	if err == nil {
		return nil
	}
	var ve *domain.SchemaValidationError
	if !errors.As(err, &ve) {
		return err
	}
	secrets := make([]string, 0, len(sentinels))
	for _, v := range sentinels {
		secrets = append(secrets, v)
	}
	redacted := make([]domain.SchemaViolation, len(ve.Violations))
	for i, v := range ve.Violations {
		v.Message = domain.RedactValues(v.Message, secrets)
		redacted[i] = v
	}
	return domain.NewSchemaValidationError(ve.SchemaFile, redacted)
}

func layerExists(ctx context.Context, expander portout.PathExpander, layer resolvedLayer) (bool, error) {
	if layer.literal {
		_, err := os.Stat(layer.path)
		if err == nil {
			return true, nil
		}
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}

	matches, err := expander.Expand(ctx, layer.path)
	if err != nil {
		return false, err
	}
	return len(matches) > 0, nil
}
