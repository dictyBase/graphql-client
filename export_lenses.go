package main

import (
	"context"
	"os"
	"time"

	F "github.com/IBM/fp-go/v2/function"
	L "github.com/IBM/fp-go/v2/optics/lens"
	graphql "github.com/hasura/go-graphql-client"
	"github.com/urfave/cli/v3"
)

var (
	// Lenses on exportCLIArgs.
	exportCLICtxLens = L.MakeLens(
		func(a exportCLIArgs) context.Context { return a.Context },
		func(a exportCLIArgs, v context.Context) exportCLIArgs {
			a.Context = v
			return a
		},
	)
	exportCLICmdLens = L.MakeLens(
		func(a exportCLIArgs) *cli.Command { return a.Command },
		func(a exportCLIArgs, v *cli.Command) exportCLIArgs {
			a.Command = v
			return a
		},
	)

	// Lenses on exportConfig.
	exportCfgCtxLens = L.MakeLens(
		func(c exportConfig) context.Context { return c.Ctx },
		func(c exportConfig, v context.Context) exportConfig {
			c.Ctx = v
			return c
		},
	)
	exportCfgEndpointLens = L.MakeLens(
		func(c exportConfig) string { return c.Endpoint },
		func(c exportConfig, v string) exportConfig {
			c.Endpoint = v
			return c
		},
	)
	exportCfgOutPathLens = L.MakeLens(
		func(c exportConfig) string { return c.OutPath },
		func(c exportConfig, v string) exportConfig {
			c.OutPath = v
			return c
		},
	)
	exportCfgMaxDropLens = L.MakeLens(
		func(c exportConfig) float64 { return c.MaxDrop },
		func(c exportConfig, v float64) exportConfig {
			c.MaxDrop = v
			return c
		},
	)
	exportCfgClientLens = L.MakeLens(
		func(c exportConfig) *graphql.Client { return c.Client },
		func(c exportConfig, v *graphql.Client) exportConfig {
			c.Client = v
			return c
		},
	)
	exportCfgStrainPageSizeLens = L.MakeLens(
		func(c exportConfig) int { return c.StrainPageSize },
		func(c exportConfig, v int) exportConfig {
			c.StrainPageSize = v
			return c
		},
	)
	exportCfgPlasmidPageSizeLens = L.MakeLens(
		func(c exportConfig) int { return c.PlasmidPageSize },
		func(c exportConfig, v int) exportConfig {
			c.PlasmidPageSize = v
			return c
		},
	)
	exportCfgMaxAttemptsLens = L.MakeLens(
		func(c exportConfig) int { return c.MaxAttempts },
		func(c exportConfig, v int) exportConfig {
			c.MaxAttempts = v
			return c
		},
	)
	exportCfgBaseBackoffLens = L.MakeLens(
		func(c exportConfig) time.Duration { return c.BaseBackoff },
		func(c exportConfig, v time.Duration) exportConfig {
			c.BaseBackoff = v
			return c
		},
	)
	exportCfgPageDelayLens = L.MakeLens(
		func(c exportConfig) time.Duration { return c.PageDelay },
		func(c exportConfig, v time.Duration) exportConfig {
			c.PageDelay = v
			return c
		},
	)
	exportCfgNowLens = L.MakeLens(
		func(c exportConfig) func() time.Time { return c.Now },
		func(c exportConfig, v func() time.Time) exportConfig {
			c.Now = v
			return c
		},
	)

	// Lenses on CatalogStrain.
	catalogStrainIDLens = L.MakeLens(
		func(s CatalogStrain) string { return s.ID },
		func(s CatalogStrain, v string) CatalogStrain {
			s.ID = v
			return s
		},
	)
	catalogStrainLabelLens = L.MakeLens(
		func(s CatalogStrain) string { return s.Label },
		func(s CatalogStrain, v string) CatalogStrain {
			s.Label = v
			return s
		},
	)
	catalogStrainInStockLens = L.MakeLens(
		func(s CatalogStrain) bool { return s.InStock },
		func(s CatalogStrain, v bool) CatalogStrain {
			s.InStock = v
			return s
		},
	)
	catalogStrainSummaryLens = L.MakeLens(
		func(s CatalogStrain) string { return s.Summary },
		func(s CatalogStrain, v string) CatalogStrain {
			s.Summary = v
			return s
		},
	)
	catalogStrainGenotypeLens = L.MakeLens(
		func(s CatalogStrain) string { return s.Genotype },
		func(s CatalogStrain, v string) CatalogStrain {
			s.Genotype = v
			return s
		},
	)
	catalogStrainPhenotypeLens = L.MakeLens(
		func(s CatalogStrain) string { return s.Phenotype },
		func(s CatalogStrain, v string) CatalogStrain {
			s.Phenotype = v
			return s
		},
	)
	catalogStrainNamesLens = L.MakeLens(
		func(s CatalogStrain) []string { return s.Names },
		func(s CatalogStrain, v []string) CatalogStrain {
			s.Names = v
			return s
		},
	)

	// Lenses on CatalogPlasmid.
	catalogPlasmidIDLens = L.MakeLens(
		func(p CatalogPlasmid) string { return p.ID },
		func(p CatalogPlasmid, v string) CatalogPlasmid {
			p.ID = v
			return p
		},
	)
	catalogPlasmidNameLens = L.MakeLens(
		func(p CatalogPlasmid) string { return p.Name },
		func(p CatalogPlasmid, v string) CatalogPlasmid {
			p.Name = v
			return p
		},
	)
	catalogPlasmidInStockLens = L.MakeLens(
		func(p CatalogPlasmid) bool { return p.InStock },
		func(p CatalogPlasmid, v bool) CatalogPlasmid {
			p.InStock = v
			return p
		},
	)
	catalogPlasmidDescLens = L.MakeLens(
		func(p CatalogPlasmid) string { return p.Description },
		func(p CatalogPlasmid, v string) CatalogPlasmid {
			p.Description = v
			return p
		},
	)
	catalogPlasmidDepositorLens = L.MakeLens(
		func(p CatalogPlasmid) string { return p.Depositor },
		func(p CatalogPlasmid, v string) CatalogPlasmid {
			p.Depositor = v
			return p
		},
	)
	catalogPlasmidGenbankLens = L.MakeLens(
		func(p CatalogPlasmid) string { return p.Genbank },
		func(p CatalogPlasmid, v string) CatalogPlasmid {
			p.Genbank = v
			return p
		},
	)
	catalogPlasmidGoldenBraidLens = L.MakeLens(
		func(p CatalogPlasmid) bool { return p.GoldenBraid },
		func(p CatalogPlasmid, v bool) CatalogPlasmid {
			p.GoldenBraid = v
			return p
		},
	)

	// Lenses on ExportSource and _meta structs.
	exportSourceNameLens = L.MakeLens(
		func(s ExportSource) string { return s.Name },
		func(s ExportSource, v string) ExportSource {
			s.Name = v
			return s
		},
	)
	exportSourceAPILens = L.MakeLens(
		func(s ExportSource) string { return s.API },
		func(s ExportSource, v string) ExportSource {
			s.API = v
			return s
		},
	)
	exportSourceLicenseLens = L.MakeLens(
		func(s ExportSource) string { return s.License },
		func(s ExportSource, v string) ExportSource {
			s.License = v
			return s
		},
	)

	stockCenterCountsStrainsLens = L.MakeLens(
		func(c StockCenterCounts) int { return c.Strains },
		func(c StockCenterCounts, v int) StockCenterCounts {
			c.Strains = v
			return c
		},
	)
	stockCenterCountsPlasmidsLens = L.MakeLens(
		func(c StockCenterCounts) int { return c.Plasmids },
		func(c StockCenterCounts, v int) StockCenterCounts {
			c.Plasmids = v
			return c
		},
	)
	stockCenterCountsGoldenBraidLens = L.MakeLens(
		func(c StockCenterCounts) int { return c.GoldenBraid },
		func(c StockCenterCounts, v int) StockCenterCounts {
			c.GoldenBraid = v
			return c
		},
	)
	stockCenterCountsRegularLens = L.MakeLens(
		func(c StockCenterCounts) int { return c.Regular },
		func(c StockCenterCounts, v int) StockCenterCounts {
			c.Regular = v
			return c
		},
	)
	stockCenterCountsBacterialLens = L.MakeLens(
		func(c StockCenterCounts) int { return c.Bacterial },
		func(c StockCenterCounts, v int) StockCenterCounts {
			c.Bacterial = v
			return c
		},
	)
	stockCenterCountsBacterialIDsLens = L.MakeLens(
		func(c StockCenterCounts) []string { return c.BacterialIDs },
		func(c StockCenterCounts, v []string) StockCenterCounts {
			c.BacterialIDs = v
			return c
		},
	)

	stockCenterMetaDescLens = L.MakeLens(
		func(m StockCenterMeta) string { return m.Description },
		func(m StockCenterMeta, v string) StockCenterMeta {
			m.Description = v
			return m
		},
	)
	stockCenterMetaGeneratedAtLens = L.MakeLens(
		func(m StockCenterMeta) string { return m.GeneratedAt },
		func(m StockCenterMeta, v string) StockCenterMeta {
			m.GeneratedAt = v
			return m
		},
	)
	stockCenterMetaSchemaVerLens = L.MakeLens(
		func(m StockCenterMeta) string { return m.SchemaVersion },
		func(m StockCenterMeta, v string) StockCenterMeta {
			m.SchemaVersion = v
			return m
		},
	)
	stockCenterMetaSourceLens = L.MakeLens(
		func(m StockCenterMeta) ExportSource { return m.Source },
		func(m StockCenterMeta, v ExportSource) StockCenterMeta {
			m.Source = v
			return m
		},
	)
	stockCenterMetaCountsLens = L.MakeLens(
		func(m StockCenterMeta) StockCenterCounts { return m.Counts },
		func(m StockCenterMeta, v StockCenterCounts) StockCenterMeta {
			m.Counts = v
			return m
		},
	)

	stockCenterExportMetaLens = L.MakeLens(
		func(e StockCenterExport) StockCenterMeta { return e.Meta },
		func(e StockCenterExport, v StockCenterMeta) StockCenterExport {
			e.Meta = v
			return e
		},
	)
	stockCenterExportStrainsLens = L.MakeLens(
		func(e StockCenterExport) []CatalogStrain { return e.Strains },
		func(e StockCenterExport, v []CatalogStrain) StockCenterExport {
			e.Strains = v
			return e
		},
	)
	stockCenterExportPlasmidsLens = L.MakeLens(
		func(e StockCenterExport) []CatalogPlasmid { return e.Plasmids },
		func(e StockCenterExport, v []CatalogPlasmid) StockCenterExport {
			e.Plasmids = v
			return e
		},
	)

	stockGWDICountsStrainsLens = L.MakeLens(
		func(c StockGWDICounts) int { return c.Strains },
		func(c StockGWDICounts, v int) StockGWDICounts {
			c.Strains = v
			return c
		},
	)

	stockGWDIMetaDescLens = L.MakeLens(
		func(m StockGWDIMeta) string { return m.Description },
		func(m StockGWDIMeta, v string) StockGWDIMeta {
			m.Description = v
			return m
		},
	)
	stockGWDIMetaGeneratedAtLens = L.MakeLens(
		func(m StockGWDIMeta) string { return m.GeneratedAt },
		func(m StockGWDIMeta, v string) StockGWDIMeta {
			m.GeneratedAt = v
			return m
		},
	)
	stockGWDIMetaSchemaVerLens = L.MakeLens(
		func(m StockGWDIMeta) string { return m.SchemaVersion },
		func(m StockGWDIMeta, v string) StockGWDIMeta {
			m.SchemaVersion = v
			return m
		},
	)
	stockGWDIMetaSourceLens = L.MakeLens(
		func(m StockGWDIMeta) ExportSource { return m.Source },
		func(m StockGWDIMeta, v ExportSource) StockGWDIMeta {
			m.Source = v
			return m
		},
	)
	stockGWDIMetaCountsLens = L.MakeLens(
		func(m StockGWDIMeta) StockGWDICounts { return m.Counts },
		func(m StockGWDIMeta, v StockGWDICounts) StockGWDIMeta {
			m.Counts = v
			return m
		},
	)

	stockGWDIExportMetaLens = L.MakeLens(
		func(e StockGWDIExport) StockGWDIMeta { return e.Meta },
		func(e StockGWDIExport, v StockGWDIMeta) StockGWDIExport {
			e.Meta = v
			return e
		},
	)
	stockGWDIExportStrainsLens = L.MakeLens(
		func(e StockGWDIExport) []CatalogStrain { return e.Strains },
		func(e StockGWDIExport, v []CatalogStrain) StockGWDIExport {
			e.Strains = v
			return e
		},
	)

	// Lenses on stockCenterState.
	scStateConfigLens = L.MakeLens(
		func(s stockCenterState) exportConfig { return s.Config },
		func(s stockCenterState, v exportConfig) stockCenterState {
			s.Config = v
			return s
		},
	)
	scStateRegularLens = L.MakeLens(
		func(s stockCenterState) []ExportStrain { return s.Regular },
		func(s stockCenterState, v []ExportStrain) stockCenterState {
			s.Regular = v
			return s
		},
	)
	scStateBacterialLens = L.MakeLens(
		func(s stockCenterState) []ExportStrain { return s.Bacterial },
		func(s stockCenterState, v []ExportStrain) stockCenterState {
			s.Bacterial = v
			return s
		},
	)
	scStateRegularPlasmidsLens = L.MakeLens(
		func(s stockCenterState) []ExportPlasmid { return s.RegularPlasmids },
		func(s stockCenterState, v []ExportPlasmid) stockCenterState {
			s.RegularPlasmids = v
			return s
		},
	)
	scStateGoldenBraidPlasmidsLens = L.MakeLens(
		func(s stockCenterState) []ExportPlasmid { return s.GoldenBraidPlasmids },
		func(s stockCenterState, v []ExportPlasmid) stockCenterState {
			s.GoldenBraidPlasmids = v
			return s
		},
	)
	scStateCatalogLens = L.MakeLens(
		func(s stockCenterState) StockCenterExport { return s.Catalog },
		func(s stockCenterState, v StockCenterExport) stockCenterState {
			s.Catalog = v
			return s
		},
	)
	scStateEncodedLens = L.MakeLens(
		func(s stockCenterState) []byte { return s.Encoded },
		func(s stockCenterState, v []byte) stockCenterState {
			s.Encoded = v
			return s
		},
	)

	// Lenses on stockGWDIState.
	gwdiStateConfigLens = L.MakeLens(
		func(s stockGWDIState) exportConfig { return s.Config },
		func(s stockGWDIState, v exportConfig) stockGWDIState {
			s.Config = v
			return s
		},
	)
	gwdiStateStrainsLens = L.MakeLens(
		func(s stockGWDIState) []ExportStrain { return s.GWDI },
		func(s stockGWDIState, v []ExportStrain) stockGWDIState {
			s.GWDI = v
			return s
		},
	)
	gwdiStateCatalogLens = L.MakeLens(
		func(s stockGWDIState) StockGWDIExport { return s.Catalog },
		func(s stockGWDIState, v StockGWDIExport) stockGWDIState {
			s.Catalog = v
			return s
		},
	)
	gwdiStateEncodedLens = L.MakeLens(
		func(s stockGWDIState) []byte { return s.Encoded },
		func(s stockGWDIState, v []byte) stockGWDIState {
			s.Encoded = v
			return s
		},
	)

	// Lenses on countCheckSpec.
	countCheckNameLens = L.MakeLens(
		func(c countCheckSpec) string { return c.Name },
		func(c countCheckSpec, v string) countCheckSpec {
			c.Name = v
			return c
		},
	)
	countCheckPrevLens = L.MakeLens(
		func(c countCheckSpec) int { return c.Prev },
		func(c countCheckSpec, v int) countCheckSpec {
			c.Prev = v
			return c
		},
	)
	countCheckCurrLens = L.MakeLens(
		func(c countCheckSpec) int { return c.Curr },
		func(c countCheckSpec, v int) countCheckSpec {
			c.Curr = v
			return c
		},
	)
	countCheckMaxDropLens = L.MakeLens(
		func(c countCheckSpec) float64 { return c.MaxDrop },
		func(c countCheckSpec, v float64) countCheckSpec {
			c.MaxDrop = v
			return c
		},
	)

	// Lenses on atomicWriteSpec.
	atomicWritePathLens = L.MakeLens(
		func(w atomicWriteSpec) string { return w.Path },
		func(w atomicWriteSpec, v string) atomicWriteSpec {
			w.Path = v
			return w
		},
	)
	atomicWriteDataLens = L.MakeLens(
		func(w atomicWriteSpec) []byte { return w.Data },
		func(w atomicWriteSpec, v []byte) atomicWriteSpec {
			w.Data = v
			return w
		},
	)

	// Lenses on atomicWriteState.
	awsTargetLens = L.MakeLens(
		func(s atomicWriteState) string { return s.Target },
		func(s atomicWriteState, v string) atomicWriteState {
			s.Target = v
			return s
		},
	)
	awsDirLens = L.MakeLens(
		func(s atomicWriteState) string { return s.Dir },
		func(s atomicWriteState, v string) atomicWriteState {
			s.Dir = v
			return s
		},
	)
	awsDataLens = L.MakeLens(
		func(s atomicWriteState) []byte { return s.Data },
		func(s atomicWriteState, v []byte) atomicWriteState {
			s.Data = v
			return s
		},
	)
	awsTempFileLens = L.MakeLens(
		func(s atomicWriteState) *os.File { return s.TempFile },
		func(s atomicWriteState, v *os.File) atomicWriteState {
			s.TempFile = v
			return s
		},
	)
	awsTempPathLens = L.MakeLens(
		func(s atomicWriteState) string { return s.TempPath },
		func(s atomicWriteState, v string) atomicWriteState {
			s.TempPath = v
			return s
		},
	)

	// Lenses on strainFetchSpec.
	strainFetchCfgLens = L.MakeLens(
		func(s strainFetchSpec) exportConfig { return s.Config },
		func(s strainFetchSpec, v exportConfig) strainFetchSpec {
			s.Config = v
			return s
		},
	)
	strainFetchTypeLens = L.MakeLens(
		func(s strainFetchSpec) StrainType { return s.StrainType },
		func(s strainFetchSpec, v StrainType) strainFetchSpec {
			s.StrainType = v
			return s
		},
	)

	// Lenses on plasmidFetchSpec.
	plasmidFetchCfgLens = L.MakeLens(
		func(s plasmidFetchSpec) exportConfig { return s.Config },
		func(s plasmidFetchSpec, v exportConfig) plasmidFetchSpec {
			s.Config = v
			return s
		},
	)
	plasmidFetchTypeLens = L.MakeLens(
		func(s plasmidFetchSpec) PlasmidType { return s.PlasmidType },
		func(s plasmidFetchSpec, v PlasmidType) plasmidFetchSpec {
			s.PlasmidType = v
			return s
		},
	)

	// Composed lenses on stockCenterState and stockGWDIState.
	scOutPathLens = F.Pipe1(
		scStateConfigLens,
		L.Compose[stockCenterState](exportCfgOutPathLens),
	)
	scMaxDropLens = F.Pipe1(
		scStateConfigLens,
		L.Compose[stockCenterState](exportCfgMaxDropLens),
	)
	gwdiOutPathLens = F.Pipe1(
		gwdiStateConfigLens,
		L.Compose[stockGWDIState](exportCfgOutPathLens),
	)
	gwdiMaxDropLens = F.Pipe1(
		gwdiStateConfigLens,
		L.Compose[stockGWDIState](exportCfgMaxDropLens),
	)
)

func retryCfgLens[T any]() L.Lens[retryLoopState[T], exportConfig] {
	return L.MakeLens(
		func(s retryLoopState[T]) exportConfig { return s.Config },
		func(s retryLoopState[T], v exportConfig) retryLoopState[T] {
			s.Config = v
			return s
		},
	)
}

func retryAttemptLens[T any]() L.Lens[retryLoopState[T], int] {
	return L.MakeLens(
		func(s retryLoopState[T]) int { return s.Attempt },
		func(s retryLoopState[T], v int) retryLoopState[T] {
			s.Attempt = v
			return s
		},
	)
}

func retryOpLens[T any]() L.Lens[retryLoopState[T], func() (T, error)] {
	return L.MakeLens(
		func(s retryLoopState[T]) func() (T, error) { return s.Op },
		func(s retryLoopState[T], v func() (T, error)) retryLoopState[T] {
			s.Op = v
			return s
		},
	)
}

func pageCfgLens[T any]() L.Lens[pageLoopState[T], exportConfig] {
	return L.MakeLens(
		func(s pageLoopState[T]) exportConfig { return s.Config },
		func(s pageLoopState[T], v exportConfig) pageLoopState[T] {
			s.Config = v
			return s
		},
	)
}

func pageCursorLens[T any]() L.Lens[pageLoopState[T], int] {
	return L.MakeLens(
		func(s pageLoopState[T]) int { return s.Cursor },
		func(s pageLoopState[T], v int) pageLoopState[T] {
			s.Cursor = v
			return s
		},
	)
}

func pageItemsLens[T any]() L.Lens[pageLoopState[T], []T] {
	return L.MakeLens(
		func(s pageLoopState[T]) []T { return s.Items },
		func(s pageLoopState[T], v []T) pageLoopState[T] {
			s.Items = v
			return s
		},
	)
}
