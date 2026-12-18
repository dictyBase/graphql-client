package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	A "github.com/IBM/fp-go/v2/array"
	E "github.com/IBM/fp-go/v2/either"
	F "github.com/IBM/fp-go/v2/function"
	IO "github.com/IBM/fp-go/v2/io"
	IOE "github.com/IBM/fp-go/v2/ioeither"
	IOEF "github.com/IBM/fp-go/v2/ioeither/file"
	J "github.com/IBM/fp-go/v2/json"
	O "github.com/IBM/fp-go/v2/option"
	"github.com/santhosh-tekuri/jsonschema/v6"

	eithererr "github.com/dictyBase/fp-go-loom/eithererr"
	predarrays "github.com/dictyBase/fp-go-loom/predicate/array"
)

const (
	stockCenterSchemaURL = "https://dictycr.org/schemas/stock-export/stock_center.schema.json"
	stockGWDISchemaURL   = "https://dictycr.org/schemas/stock-export/stock_gwdi.schema.json"
	atomicTempPattern    = ".dsc-export-*.tmp"
	percentScale         = 100.0
)

//go:embed schemas/stock_center.schema.json
var stockCenterSchemaBytes []byte

//go:embed schemas/stock_gwdi.schema.json
var stockGWDISchemaBytes []byte

var (
	isNonEmptyCatalogStrains  = predarrays.IsNonEmpty[CatalogStrain]()
	isNonEmptyCatalogPlasmids = predarrays.IsNonEmpty[CatalogPlasmid]()
	errEmptyCatalogStrains    = eithererr.ConstErr[StockCenterExport](
		"stock_center export has zero strains",
	)
	errEmptyCatalogPlasmids = eithererr.ConstErr[StockCenterExport](
		"stock_center export has zero plasmids",
	)
	errEmptyGWDIStrains = eithererr.ConstErr[StockGWDIExport](
		"stock_gwdi export has zero strains",
	)
	countBaselineGoldenBraid = F.Flow2(
		A.Filter(isBaselineGoldenBraid),
		A.Size[baselinePlasmid],
	)
	compiledStockCenterSchema = sync.OnceValues(func() (*jsonschema.Schema, error) {
		return E.Unwrap(compileEmbeddedSchema(stockCenterSchemaBytes, stockCenterSchemaURL))
	})
	compiledStockGWDISchema = sync.OnceValues(func() (*jsonschema.Schema, error) {
		return E.Unwrap(compileEmbeddedSchema(stockGWDISchemaBytes, stockGWDISchemaURL))
	})
)

func isBaselineGoldenBraid(p baselinePlasmid) bool {
	return p.GoldenBraid
}

func encodeCatalogJSON[T any](v T) E.Either[error, []byte] {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	err := enc.Encode(v)
	return E.TryCatchError(bytes.TrimRight(buf.Bytes(), "\n"), err)
}

// fp-go:allow-trivial-delegate reused jsonschema bytes-to-Either adapter
func unmarshalJSONSchemaDoc(raw []byte) E.Either[error, any] {
	return E.TryCatchError(jsonschema.UnmarshalJSON(bytes.NewReader(raw)))
}

func addSchemaResource(
	schemaURL string,
	doc any,
) E.Either[error, *jsonschema.Compiler] {
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	return E.TryCatchError(compiler, compiler.AddResource(schemaURL, doc))
}

func compileSchemaURL(
	schemaURL string,
	compiler *jsonschema.Compiler,
) E.Either[error, *jsonschema.Schema] {
	return E.TryCatchError(compiler.Compile(schemaURL))
}

func compileEmbeddedSchema(
	schemaBytes []byte,
	schemaURL string,
) E.Either[error, *jsonschema.Schema] {
	return F.Pipe3(
		schemaBytes,
		unmarshalJSONSchemaDoc,
		E.Chain(F.Bind1st(addSchemaResource, schemaURL)),
		E.Chain(F.Bind1st(compileSchemaURL, schemaURL)),
	)
}

func validateInstanceWithSchema(
	schema *jsonschema.Schema,
	instance any,
) E.Either[error, any] {
	return E.TryCatchError(instance, schema.Validate(instance))
}

func wrapSchemaValidationErr(schemaURL string, err error) error {
	return fmt.Errorf("schema validation failed (%s): %w", schemaURL, err)
}

func validateWithCompiledSchema(
	schemaLoader func() (*jsonschema.Schema, error),
	schemaURL string,
	data []byte,
) E.Either[error, []byte] {
	return F.Pipe3(
		E.TryCatchError(schemaLoader()),
		E.Chain(F.Bind1st(validateJSONAgainstSchema, data)),
		E.MapLeft[[]byte](F.Bind1st(wrapSchemaValidationErr, schemaURL)),
		E.Map[error](F.Constant1[[]byte](data)),
	)
}

func validateJSONAgainstSchema(
	data []byte,
	schema *jsonschema.Schema,
) E.Either[error, []byte] {
	return F.Pipe3(
		data,
		unmarshalJSONSchemaDoc,
		E.Chain(F.Bind1st(validateInstanceWithSchema, schema)),
		E.Map[error](F.Constant1[any](data)),
	)
}

func validateStockCenterSchema(data []byte) E.Either[error, []byte] {
	return validateWithCompiledSchema(
		compiledStockCenterSchema,
		stockCenterSchemaURL,
		data,
	)
}

func validateStockGWDISchema(data []byte) E.Either[error, []byte] {
	return validateWithCompiledSchema(
		compiledStockGWDISchema,
		stockGWDISchemaURL,
		data,
	)
}

func hasStockCenterStrains(c StockCenterExport) bool {
	return isNonEmptyCatalogStrains(c.Strains)
}

func hasStockCenterPlasmids(c StockCenterExport) bool {
	return isNonEmptyCatalogPlasmids(c.Plasmids)
}

func hasGWDIStrains(c StockGWDIExport) bool {
	return isNonEmptyCatalogStrains(c.Strains)
}

func stockCenterCountsMatch(c StockCenterExport) bool {
	return c.Meta.Counts.Strains == len(c.Strains) &&
		c.Meta.Counts.Plasmids == len(c.Plasmids) &&
		c.Meta.Counts.GoldenBraid == countGoldenBraid(c.Plasmids)
}

func errStockCenterCountMismatch(c StockCenterExport) error {
	return fmt.Errorf(
		"stock_center _meta.counts mismatch: meta=(%d,%d,%d) actual=(%d,%d,%d)",
		c.Meta.Counts.Strains,
		c.Meta.Counts.Plasmids,
		c.Meta.Counts.GoldenBraid,
		len(c.Strains),
		len(c.Plasmids),
		countGoldenBraid(c.Plasmids),
	)
}

func hasUniqueCatalogStrainIDs(strains []CatalogStrain) bool {
	ids := F.Pipe1(strains, A.Map(catalogStrainIDLens.Get))
	return len(A.StrictUniq(ids)) == len(ids)
}

func hasUniqueCatalogPlasmidIDs(plasmids []CatalogPlasmid) bool {
	ids := F.Pipe1(plasmids, A.Map(catalogPlasmidIDLens.Get))
	return len(A.StrictUniq(ids)) == len(ids)
}

func stockCenterUniqueIDs(c StockCenterExport) bool {
	return hasUniqueCatalogStrainIDs(c.Strains) &&
		hasUniqueCatalogPlasmidIDs(c.Plasmids)
}

func ValidateStockCenterInvariants(
	c StockCenterExport,
) E.Either[error, StockCenterExport] {
	return F.Pipe4(
		c,
		E.FromPredicate(hasStockCenterStrains, errEmptyCatalogStrains),
		E.Chain(E.FromPredicate(hasStockCenterPlasmids, errEmptyCatalogPlasmids)),
		E.Chain(E.FromPredicate(
			stockCenterCountsMatch,
			errStockCenterCountMismatch,
		)),
		E.Chain(E.FromPredicate(
			stockCenterUniqueIDs,
			eithererr.ConstErr[StockCenterExport](
				"stock_center export contains duplicate strain or plasmid ids",
			),
		)),
	)
}

func gwdiCountsMatch(c StockGWDIExport) bool {
	return c.Meta.Counts.Strains == len(c.Strains)
}

func errGWDICountMismatch(c StockGWDIExport) error {
	return fmt.Errorf(
		"stock_gwdi _meta.counts.strains mismatch: meta=%d actual=%d",
		c.Meta.Counts.Strains,
		len(c.Strains),
	)
}

func gwdiUniqueIDs(c StockGWDIExport) bool {
	return hasUniqueCatalogStrainIDs(c.Strains)
}

func ValidateStockGWDIInvariants(
	c StockGWDIExport,
) E.Either[error, StockGWDIExport] {
	return F.Pipe3(
		c,
		E.FromPredicate(hasGWDIStrains, errEmptyGWDIStrains),
		E.Chain(E.FromPredicate(gwdiCountsMatch, errGWDICountMismatch)),
		E.Chain(E.FromPredicate(
			gwdiUniqueIDs,
			eithererr.ConstErr[StockGWDIExport](
				"stock_gwdi export contains duplicate strain ids",
			),
		)),
	)
}

func withinMaxDrop(spec countCheckSpec) bool {
	return spec.Prev <= 0 ||
		spec.Curr >= spec.Prev ||
		float64(spec.Prev-spec.Curr)/float64(spec.Prev) <= spec.MaxDrop
}

func errShrinkDrop(spec countCheckSpec) error {
	drop := float64(spec.Prev-spec.Curr) / float64(spec.Prev)
	return fmt.Errorf(
		"%s count dropped from %d to %d (%.2f%% > max-drop %.2f%%)",
		spec.Name,
		spec.Prev,
		spec.Curr,
		drop*percentScale,
		spec.MaxDrop*percentScale,
	)
}

func checkCountDrop(spec countCheckSpec) E.Either[error, countCheckSpec] {
	return F.Pipe1(
		spec,
		E.FromPredicate(withinMaxDrop, errShrinkDrop),
	)
}

func makeCountCheckSpec(
	name string,
	prev int,
	curr int,
	maxDrop float64,
) countCheckSpec {
	return F.Pipe4(
		countCheckSpec{},
		countCheckNameLens.Set(name),
		countCheckPrevLens.Set(prev),
		countCheckCurrLens.Set(curr),
		countCheckMaxDropLens.Set(maxDrop),
	)
}

func isNotExistErr(err error) bool {
	return errors.Is(err, os.ErrNotExist)
}

func wrapReadBaselineErr(path string, err error) IOE.IOEither[error, O.Option[[]byte]] {
	return IOE.Left[O.Option[[]byte]](
		fmt.Errorf("read existing baseline %s: %w", path, err),
	)
}

func recoverMissingBaseline(
	path string,
	err error,
) IOE.IOEither[error, O.Option[[]byte]] {
	return F.Pipe2(
		err,
		O.FromPredicate(isNotExistErr),
		O.Fold(
			F.Constant(wrapReadBaselineErr(path, err)),
			F.Constant1[error](IOE.Of[error](O.None[[]byte]())),
		),
	)
}

func readOptionalBaselineIO(
	path string,
) IOE.IOEither[error, O.Option[[]byte]] {
	return F.Pipe2(
		IOEF.ReadFile(filepath.Clean(path)),
		IOE.Map[error](O.Some[[]byte]),
		IOE.OrElse(F.Bind1st(recoverMissingBaseline, path)),
	)
}

func verifyStockCenterBaselineBytes(
	state stockCenterState,
	raw []byte,
) E.Either[error, stockCenterState] {
	return F.Pipe2(
		raw,
		J.Unmarshal[baselineStockCenter],
		E.Chain(F.Bind1st(verifyStockCenterBaseline, state)),
	)
}

func verifyStockCenterBaseline(
	state stockCenterState,
	prev baselineStockCenter,
) E.Either[error, stockCenterState] {
	maxDrop := scMaxDropLens.Get(state)
	catalog := scStateCatalogLens.Get(state)
	checks := A.From(
		makeCountCheckSpec("strains", len(prev.Strains), len(catalog.Strains), maxDrop),
		makeCountCheckSpec("plasmids", len(prev.Plasmids), len(catalog.Plasmids), maxDrop),
		makeCountCheckSpec(
			"goldenbraid",
			countBaselineGoldenBraid(prev.Plasmids),
			countGoldenBraid(catalog.Plasmids),
			maxDrop,
		),
	)
	return F.Pipe2(
		checks,
		E.TraverseArray(checkCountDrop),
		E.Map[error](F.Constant1[[]countCheckSpec](state)),
	)
}

func verifyStockCenterBaselineOpt(
	state stockCenterState,
	rawOpt O.Option[[]byte],
) E.Either[error, stockCenterState] {
	return F.Pipe1(
		rawOpt,
		O.Fold(
			F.Constant(E.Right[error](state)),
			F.Bind1st(verifyStockCenterBaselineBytes, state),
		),
	)
}

// fp-go:allow-trivial-delegate domain shrink-guard stage for stock_center.json baseline
func checkStockCenterShrink(
	state stockCenterState,
) IOE.IOEither[error, stockCenterState] {
	return F.Pipe2(
		scOutPathLens.Get(state),
		readOptionalBaselineIO,
		IOE.ChainEitherK(F.Bind1st(verifyStockCenterBaselineOpt, state)),
	)
}

func verifyStockGWDIBaselineBytes(
	state stockGWDIState,
	raw []byte,
) E.Either[error, stockGWDIState] {
	return F.Pipe2(
		raw,
		J.Unmarshal[baselineStockGWDI],
		E.Chain(F.Bind1st(verifyStockGWDIBaseline, state)),
	)
}

func verifyStockGWDIBaseline(
	state stockGWDIState,
	prev baselineStockGWDI,
) E.Either[error, stockGWDIState] {
	maxDrop := gwdiMaxDropLens.Get(state)
	catalog := gwdiStateCatalogLens.Get(state)
	check := makeCountCheckSpec(
		"strains",
		len(prev.Strains),
		len(catalog.Strains),
		maxDrop,
	)
	return F.Pipe2(
		check,
		checkCountDrop,
		E.Map[error](F.Constant1[countCheckSpec](state)),
	)
}

func verifyStockGWDIBaselineOpt(
	state stockGWDIState,
	rawOpt O.Option[[]byte],
) E.Either[error, stockGWDIState] {
	return F.Pipe1(
		rawOpt,
		O.Fold(
			F.Constant(E.Right[error](state)),
			F.Bind1st(verifyStockGWDIBaselineBytes, state),
		),
	)
}

// fp-go:allow-trivial-delegate domain shrink-guard stage for stock_gwdi.json baseline
func checkStockGWDIShrink(
	state stockGWDIState,
) IOE.IOEither[error, stockGWDIState] {
	return F.Pipe2(
		gwdiOutPathLens.Get(state),
		readOptionalBaselineIO,
		IOE.ChainEitherK(F.Bind1st(verifyStockGWDIBaselineOpt, state)),
	)
}

func initAtomicWriteState(spec atomicWriteSpec) atomicWriteState {
	target := filepath.Clean(atomicWritePathLens.Get(spec))
	return F.Pipe3(
		atomicWriteState{},
		awsTargetLens.Set(target),
		awsDirLens.Set(filepath.Dir(target)),
		awsDataLens.Set(atomicWriteDataLens.Get(spec)),
	)
}

func wrapAtomicErr(prefix string, err error) error {
	return fmt.Errorf("%s: %w", prefix, err)
}

func ensureOutputDir(state atomicWriteState) IOE.IOEither[error, atomicWriteState] {
	dir := awsDirLens.Get(state)
	return F.Pipe1(
		IOE.TryCatchError(func() (atomicWriteState, error) {
			return state, os.MkdirAll(dir, exportDirPerm)
		}),
		IOE.MapLeft[atomicWriteState](
			F.Bind1st(wrapAtomicErr, fmt.Sprintf("create output directory %s", dir)),
		),
	)
}

func attachTempFile(state atomicWriteState, tmp *os.File) atomicWriteState {
	return F.Pipe2(
		state,
		awsTempFileLens.Set(tmp),
		awsTempPathLens.Set(tmp.Name()),
	)
}

func createTempFile(state atomicWriteState) IOE.IOEither[error, atomicWriteState] {
	dir := awsDirLens.Get(state)
	return F.Pipe2(
		IOE.TryCatchError(func() (*os.File, error) {
			return os.CreateTemp(dir, atomicTempPattern)
		}),
		IOE.MapLeft[*os.File](
			F.Bind1st(wrapAtomicErr, fmt.Sprintf("create temp file in %s", dir)),
		),
		IOE.Map[error](F.Bind1st(attachTempFile, state)),
	)
}

func writeTempBytes(state atomicWriteState) IOE.IOEither[error, atomicWriteState] {
	tmp := awsTempFileLens.Get(state)
	data := awsDataLens.Get(state)
	return F.Pipe2(
		IOE.TryCatchError(func() (int, error) {
			return tmp.Write(data)
		}),
		IOE.MapLeft[int](
			F.Bind1st(wrapAtomicErr, fmt.Sprintf("write temp file %s", awsTempPathLens.Get(state))),
		),
		IOE.MapTo[error, int](state),
	)
}

func chmodTempFile(state atomicWriteState) IOE.IOEither[error, atomicWriteState] {
	tmp := awsTempFileLens.Get(state)
	return F.Pipe1(
		IOE.TryCatchError(func() (atomicWriteState, error) {
			return state, tmp.Chmod(exportFilePerm)
		}),
		IOE.MapLeft[atomicWriteState](
			F.Bind1st(wrapAtomicErr, fmt.Sprintf("chmod temp file %s", awsTempPathLens.Get(state))),
		),
	)
}

func closeTempFile(state atomicWriteState) IOE.IOEither[error, atomicWriteState] {
	tmp := awsTempFileLens.Get(state)
	return F.Pipe1(
		IOE.TryCatchError(func() (atomicWriteState, error) {
			return state, tmp.Close()
		}),
		IOE.MapLeft[atomicWriteState](
			F.Bind1st(wrapAtomicErr, fmt.Sprintf("close temp file %s", awsTempPathLens.Get(state))),
		),
	)
}

func renameTempFile(state atomicWriteState) IOE.IOEither[error, string] {
	tmpPath := awsTempPathLens.Get(state)
	target := awsTargetLens.Get(state)
	return F.Pipe1(
		IOE.TryCatchError(func() (string, error) {
			return target, os.Rename(tmpPath, target)
		}),
		IOE.MapLeft[string](
			F.Bind1st(wrapAtomicErr, fmt.Sprintf("rename temp file to %s", target)),
		),
	)
}

func cleanupTempFileIO(state atomicWriteState) IO.IO[IO.Void] {
	return IO.FromImpure(func() {
		_ = awsTempFileLens.Get(state).Close()
		_ = os.Remove(awsTempPathLens.Get(state))
	})
}

func abortTempFile(state atomicWriteState, err error) IOE.IOEither[error, string] {
	return F.Pipe1(
		IOE.FromIO[error](cleanupTempFileIO(state)),
		IOE.Chain(F.Constant1[IO.Void](IOE.Left[string](err))),
	)
}

// fp-go:allow-trivial-delegate scopes temp-file cleanup recovery strictly after os.CreateTemp
func commitTempFile(state atomicWriteState) IOE.IOEither[error, string] {
	return F.Pipe5(
		IOE.Of[error](state),
		IOE.Chain(writeTempBytes),
		IOE.Chain(chmodTempFile),
		IOE.Chain(closeTempFile),
		IOE.Chain(renameTempFile),
		IOE.OrElse(F.Bind1st(abortTempFile, state)),
	)
}

func writeFileAtomic(spec atomicWriteSpec) IOE.IOEither[error, string] {
	return F.Pipe4(
		spec,
		initAtomicWriteState,
		ensureOutputDir,
		IOE.Chain(createTempFile),
		IOE.Chain(commitTempFile),
	)
}
