package main

import (
	"context"
	"fmt"
	"math"
	"time"

	E "github.com/IBM/fp-go/v2/either"
	F "github.com/IBM/fp-go/v2/function"
	IO "github.com/IBM/fp-go/v2/io"
	IOE "github.com/IBM/fp-go/v2/ioeither"
	P "github.com/IBM/fp-go/v2/predicate"
	S "github.com/IBM/fp-go/v2/string"
	"github.com/urfave/cli/v3"

	eithererr "github.com/dictyBase/fp-go-loom/eithererr"
	ioeutils "github.com/dictyBase/fp-go-loom/ioeitherutils"
)

const msgExportWritten = "Catalog exported to %s\n"

var (
	hasValidExportEndpoint = F.Pipe1(
		S.IsNonEmpty,
		P.ContraMap(exportCLIEndpoint),
	)
	hasValidExportOutPath = F.Pipe1(
		S.IsNonEmpty,
		P.ContraMap(exportCLIOutPath),
	)
	hasValidExportMaxDrop = F.Pipe1(
		isValidMaxDrop,
		P.ContraMap(exportCLIMaxDrop),
	)
	checkExportEndpoint = E.FromPredicate(
		hasValidExportEndpoint,
		eithererr.ConstErr[exportCLIArgs]("endpoint URL is required"),
	)
	checkExportOutPath = E.FromPredicate(
		hasValidExportOutPath,
		eithererr.ConstErr[exportCLIArgs]("output file path (--out) is required"),
	)
	checkExportMaxDrop = E.FromPredicate(
		hasValidExportMaxDrop,
		eithererr.ConstErr[exportCLIArgs](
			"max-drop must be a number between 0.0 and 1.0",
		),
	)
	fetchSCRegular = F.Flow2(
		scStateConfigLens.Get,
		F.Bind1st(fetchExportStrains, StrainTypeRegular),
	)
	fetchSCBacterial = F.Flow2(
		scStateConfigLens.Get,
		F.Bind1st(fetchExportStrains, StrainTypeBacterial),
	)
	fetchSCRegularPlasmids = F.Flow2(
		scStateConfigLens.Get,
		F.Bind1st(fetchExportPlasmids, PlasmidTypeRegular),
	)
	fetchSCGoldenBraidPlasmids = F.Flow2(
		scStateConfigLens.Get,
		F.Bind1st(fetchExportPlasmids, PlasmidTypeGoldenBraid),
	)
	fetchGWDICatalogStrains = F.Flow2(
		gwdiStateConfigLens.Get,
		F.Bind1st(fetchExportStrains, StrainTypeGwdi),
	)
	encodeStockCenterCatalog = F.Flow4(
		scStateCatalogLens.Get,
		ValidateStockCenterInvariants,
		E.Chain(encodeCatalogJSON[StockCenterExport]),
		E.Chain(validateStockCenterSchema),
	)
	attachValidStockCenterJSON = F.Flow2(
		E.Of[error, stockCenterState],
		E.Bind(scStateEncodedLens.Set, encodeStockCenterCatalog),
	)
	encodeStockGWDICatalog = F.Flow4(
		gwdiStateCatalogLens.Get,
		ValidateStockGWDIInvariants,
		E.Chain(encodeCatalogJSON[StockGWDIExport]),
		E.Chain(validateStockGWDISchema),
	)
	attachValidStockGWDIJSON = F.Flow2(
		E.Of[error, stockGWDIState],
		E.Bind(gwdiStateEncodedLens.Set, encodeStockGWDICatalog),
	)
)

func exportCLIEndpoint(args exportCLIArgs) string {
	return exportCLICmdLens.Get(args).String(flagEndpoint)
}

func exportCLIOutPath(args exportCLIArgs) string {
	return exportCLICmdLens.Get(args).String(flagOut)
}

func exportCLIMaxDrop(args exportCLIArgs) float64 {
	return exportCLICmdLens.Get(args).Float64(flagMaxDrop)
}

func isValidMaxDrop(v float64) bool {
	return !math.IsNaN(v) && v >= minMaxDrop && v <= maxMaxDrop
}

func toExportConfig(args exportCLIArgs) exportConfig {
	endpoint := exportCLIEndpoint(args)
	return F.Pipe11(
		exportConfig{},
		exportCfgCtxLens.Set(exportCLICtxLens.Get(args)),
		exportCfgEndpointLens.Set(endpoint),
		exportCfgOutPathLens.Set(exportCLIOutPath(args)),
		exportCfgMaxDropLens.Set(exportCLIMaxDrop(args)),
		exportCfgClientLens.Set(newExportGraphQLClient(endpoint)),
		exportCfgStrainPageSizeLens.Set(defaultStrainPageSize),
		exportCfgPlasmidPageSizeLens.Set(defaultPlasmidPageSize),
		exportCfgMaxAttemptsLens.Set(defaultExportMaxAttempts),
		exportCfgBaseBackoffLens.Set(defaultExportBaseBackoff),
		exportCfgPageDelayLens.Set(defaultExportPageDelay),
		exportCfgNowLens.Set(time.Now),
	)
}

func toStockCenterWriteSpec(state stockCenterState) atomicWriteSpec {
	return F.Pipe2(
		atomicWriteSpec{},
		atomicWritePathLens.Set(scOutPathLens.Get(state)),
		atomicWriteDataLens.Set(scStateEncodedLens.Get(state)),
	)
}

func runStockCenterExport(cfg exportConfig) IOE.IOEither[error, string] {
	return F.Pipe11(
		stockCenterState{},
		scStateConfigLens.Set(cfg),
		IOE.Of[error, stockCenterState],
		IOE.Bind(scStateRegularLens.Set, fetchSCRegular),
		IOE.Bind(scStateBacterialLens.Set, fetchSCBacterial),
		IOE.Bind(scStateRegularPlasmidsLens.Set, fetchSCRegularPlasmids),
		IOE.Bind(
			scStateGoldenBraidPlasmidsLens.Set,
			fetchSCGoldenBraidPlasmids,
		),
		IOE.Let[error](scStateCatalogLens.Set, buildStockCenterExport),
		IOE.ChainEitherK(attachValidStockCenterJSON),
		IOE.Chain(checkStockCenterShrink),
		IOE.Map[error](toStockCenterWriteSpec),
		IOE.Chain(writeFileAtomic),
	)
}

func toStockGWDIWriteSpec(state stockGWDIState) atomicWriteSpec {
	return F.Pipe2(
		atomicWriteSpec{},
		atomicWritePathLens.Set(gwdiOutPathLens.Get(state)),
		atomicWriteDataLens.Set(gwdiStateEncodedLens.Get(state)),
	)
}

func runStockGWDIExport(cfg exportConfig) IOE.IOEither[error, string] {
	return F.Pipe8(
		stockGWDIState{},
		gwdiStateConfigLens.Set(cfg),
		IOE.Of[error, stockGWDIState],
		IOE.Bind(gwdiStateStrainsLens.Set, fetchGWDICatalogStrains),
		IOE.Let[error](gwdiStateCatalogLens.Set, buildStockGWDIExport),
		IOE.ChainEitherK(attachValidStockGWDIJSON),
		IOE.Chain(checkStockGWDIShrink),
		IOE.Map[error](toStockGWDIWriteSpec),
		IOE.Chain(writeFileAtomic),
	)
}

func printExportWritten(path string) IO.IO[IO.Void] {
	return IO.FromImpure(func() {
		fmt.Printf(msgExportWritten, path)
	})
}

func RunExportStockCenterCLI(ctx context.Context, cmd *cli.Command) error {
	return F.Pipe11(
		exportCLIArgs{},
		exportCLICtxLens.Set(ctx),
		exportCLICmdLens.Set(cmd),
		IOE.Of[error, exportCLIArgs],
		IOE.ChainEitherK(checkExportEndpoint),
		IOE.ChainEitherK(checkExportOutPath),
		IOE.ChainEitherK(checkExportMaxDrop),
		IOE.Map[error](toExportConfig),
		IOE.Chain(runStockCenterExport),
		IOE.ChainFirstIOK[error](printExportWritten),
		ioeutils.ToEither[error, string],
		E.ToError[string],
	)
}

func RunExportStockGWDICLI(ctx context.Context, cmd *cli.Command) error {
	return F.Pipe11(
		exportCLIArgs{},
		exportCLICtxLens.Set(ctx),
		exportCLICmdLens.Set(cmd),
		IOE.Of[error, exportCLIArgs],
		IOE.ChainEitherK(checkExportEndpoint),
		IOE.ChainEitherK(checkExportOutPath),
		IOE.ChainEitherK(checkExportMaxDrop),
		IOE.Map[error](toExportConfig),
		IOE.Chain(runStockGWDIExport),
		IOE.ChainFirstIOK[error](printExportWritten),
		ioeutils.ToEither[error, string],
		E.ToError[string],
	)
}
