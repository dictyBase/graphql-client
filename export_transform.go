package main

import (
	"html"
	"regexp"
	"strings"
	"time"
	"unicode"

	A "github.com/IBM/fp-go/v2/array"
	F "github.com/IBM/fp-go/v2/function"
	O "github.com/IBM/fp-go/v2/option"
	ORD "github.com/IBM/fp-go/v2/ord"
	P "github.com/IBM/fp-go/v2/predicate"
	R "github.com/IBM/fp-go/v2/record"
	S "github.com/IBM/fp-go/v2/string"

	predord "github.com/dictyBase/fp-go-loom/predicate/ord"
	predstrings "github.com/dictyBase/fp-go-loom/predicate/strings"
	"github.com/dictyBase/fp-go-loom/strutils"
)

var (
	htmlTagPattern = regexp.MustCompile(
		`<\/?[a-zA-Z][^>]*>|<!--[\s\S]*?-->`,
	)
	hasWhitespaceRune = predstrings.ContainsRuneClass(unicode.IsSpace)
	cleanPlainText    = F.Flow4(
		html.UnescapeString,
		html.UnescapeString,
		F.Bind2nd(htmlTagPattern.ReplaceAllString, ""),
		strings.TrimSpace,
	)
	cleanCollapsedText = F.Flow2(
		cleanPlainText,
		strutils.CollapseWhitespace,
	)
	dedupeExportStrains  = A.Uniq(exportStrainID)
	dedupeExportPlasmids = A.Uniq(exportPlasmidID)
	catalogStrainOrd     = ORD.Semigroup[CatalogStrain]().Concat(
		F.Pipe1(S.Ord, ORD.ContraMap(catalogStrainLowerLabel)),
		F.Pipe1(S.Ord, ORD.ContraMap(catalogStrainIDLens.Get)),
	)
	catalogPlasmidOrd = ORD.Semigroup[CatalogPlasmid]().Concat(
		F.Pipe1(S.Ord, ORD.ContraMap(catalogPlasmidLowerName)),
		F.Pipe1(S.Ord, ORD.ContraMap(catalogPlasmidIDLens.Get)),
	)
	sortCatalogStrains  = A.Sort(catalogStrainOrd)
	sortCatalogPlasmids = A.Sort(catalogPlasmidOrd)
	countGoldenBraid    = F.Flow2(
		A.Filter(catalogPlasmidGoldenBraidLens.Get),
		A.Size[CatalogPlasmid],
	)
	formatDepositor = F.Flow3(
		O.FromNillable2[ExportDepositor],
		O.Map(formatDepositorValue),
		O.GetOrElse(F.Constant("")),
	)
)

func exportStrainID(s ExportStrain) string {
	return string(s.ID)
}

func exportPlasmidID(p ExportPlasmid) string {
	return string(p.ID)
}

func exportPhenotypeTerm(p ExportPhenotype) string {
	return p.Phenotype
}

func catalogStrainLowerLabel(s CatalogStrain) string {
	return strings.ToLower(catalogStrainLabelLens.Get(s))
}

func catalogPlasmidLowerName(p CatalogPlasmid) string {
	return strings.ToLower(catalogPlasmidNameLens.Get(p))
}

func fallbackNonEmpty(fallback string, value string) string {
	return F.Pipe2(
		value,
		O.FromPredicate(S.IsNonEmpty),
		O.GetOrElse(F.Constant(fallback)),
	)
}

func buildStrainPhenotype(s ExportStrain) string {
	phenoTerms := F.Pipe3(
		s.Phenotypes,
		A.Map(exportPhenotypeTerm),
		A.Map(cleanPlainText),
		A.Filter(S.IsNonEmpty),
	)
	charTerms := F.Pipe2(
		s.Characteristics,
		A.Map(cleanPlainText),
		A.Filter(S.IsNonEmpty),
	)
	return F.Pipe2(
		A.ArrayConcatAll(phenoTerms, charTerms),
		A.StrictUniq[string],
		strutils.JoinMiddleDot,
	)
}

func isDistinctStrainName(label string) P.Predicate[string] {
	return F.Pipe1(
		S.IsNonEmpty,
		P.And(predord.NotEqualStr(label)),
	)
}

func buildStrainNames(label string, rawNames []string) []string {
	return F.Pipe3(
		rawNames,
		A.Map(cleanPlainText),
		A.Filter(isDistinctStrainName(label)),
		A.StrictUniq[string],
	)
}

func mapCatalogStrain(s ExportStrain) CatalogStrain {
	id := exportStrainID(s)
	label := F.Pipe2(
		s.Label,
		cleanPlainText,
		F.Bind1st(fallbackNonEmpty, id),
	)
	genotype := F.Pipe2(
		s.Genotypes,
		A.Map(cleanPlainText),
		strutils.JoinSemicolon,
	)
	return F.Pipe7(
		CatalogStrain{},
		catalogStrainIDLens.Set(id),
		catalogStrainLabelLens.Set(label),
		catalogStrainInStockLens.Set(s.InStock),
		catalogStrainSummaryLens.Set(cleanCollapsedText(s.Summary)),
		catalogStrainGenotypeLens.Set(genotype),
		catalogStrainPhenotypeLens.Set(buildStrainPhenotype(s)),
		catalogStrainNamesLens.Set(buildStrainNames(label, s.Names)),
	)
}

func formatDepositorValue(dep ExportDepositor) string {
	firstName := cleanCollapsedText(dep.FirstName)
	lastName := cleanCollapsedText(dep.LastName)
	fullName := strutils.JoinSpace(A.From(firstName, lastName))
	return F.Pipe2(
		lastName,
		O.FromPredicate(hasWhitespaceRune),
		O.GetOrElse(F.Constant(fullName)),
	)
}

func buildGoldenBraidSet(ids []string) map[string]bool {
	return F.Pipe1(
		ids,
		A.Reduce(upsertStringKey, R.Empty[string, bool]()),
	)
}

func upsertStringKey(acc map[string]bool, id string) map[string]bool {
	return F.Pipe1(acc, R.UpsertAt(id, true))
}

func mapCatalogPlasmid(
	gbSet map[string]bool,
	p ExportPlasmid,
) CatalogPlasmid {
	id := exportPlasmidID(p)
	name := F.Pipe2(
		p.Name,
		cleanPlainText,
		F.Bind1st(fallbackNonEmpty, id),
	)
	return F.Pipe7(
		CatalogPlasmid{},
		catalogPlasmidIDLens.Set(id),
		catalogPlasmidNameLens.Set(name),
		catalogPlasmidInStockLens.Set(p.InStock),
		catalogPlasmidDescLens.Set(cleanCollapsedText(p.Summary)),
		catalogPlasmidDepositorLens.Set(formatDepositor(p.Depositor)),
		catalogPlasmidGenbankLens.Set(strings.TrimSpace(p.GenbankAccession)),
		catalogPlasmidGoldenBraidLens.Set(R.Has(id, gbSet)),
	)
}

func buildExportSource(endpoint string) ExportSource {
	return F.Pipe3(
		ExportSource{},
		exportSourceNameLens.Set(exportSourceName),
		exportSourceAPILens.Set(endpoint),
		exportSourceLicenseLens.Set(exportSourceLicense),
	)
}

func formatGeneratedAt(nowFn func() time.Time) string {
	return nowFn().UTC().Format(time.RFC3339)
}

func buildStockCenterExport(state stockCenterState) StockCenterExport {
	cfg := scStateConfigLens.Get(state)
	regular := dedupeExportStrains(scStateRegularLens.Get(state))
	bacterial := dedupeExportStrains(scStateBacterialLens.Get(state))
	bacterialIDs := F.Pipe3(
		bacterial,
		A.Map(exportStrainID),
		A.StrictUniq[string],
		A.Sort(S.Ord),
	)
	strains := F.Pipe3(
		A.ArrayConcatAll(regular, bacterial),
		dedupeExportStrains,
		A.Map(mapCatalogStrain),
		sortCatalogStrains,
	)
	gbSet := buildGoldenBraidSet(scStateGoldenBraidIDsLens.Get(state))
	plasmids := F.Pipe3(
		scStatePlasmidsLens.Get(state),
		dedupeExportPlasmids,
		A.Map(F.Bind1st(mapCatalogPlasmid, gbSet)),
		sortCatalogPlasmids,
	)
	counts := F.Pipe6(
		StockCenterCounts{},
		stockCenterCountsStrainsLens.Set(A.Size(strains)),
		stockCenterCountsPlasmidsLens.Set(A.Size(plasmids)),
		stockCenterCountsGoldenBraidLens.Set(countGoldenBraid(plasmids)),
		stockCenterCountsRegularLens.Set(A.Size(regular)),
		stockCenterCountsBacterialLens.Set(A.Size(bacterial)),
		stockCenterCountsBacterialIDsLens.Set(bacterialIDs),
	)
	meta := F.Pipe5(
		StockCenterMeta{},
		stockCenterMetaDescLens.Set(exportStockCenterDesc),
		stockCenterMetaGeneratedAtLens.Set(
			formatGeneratedAt(exportCfgNowLens.Get(cfg)),
		),
		stockCenterMetaSchemaVerLens.Set(exportSchemaVersion),
		stockCenterMetaSourceLens.Set(
			buildExportSource(exportCfgEndpointLens.Get(cfg)),
		),
		stockCenterMetaCountsLens.Set(counts),
	)
	return F.Pipe3(
		StockCenterExport{},
		stockCenterExportMetaLens.Set(meta),
		stockCenterExportStrainsLens.Set(strains),
		stockCenterExportPlasmidsLens.Set(plasmids),
	)
}

func buildStockGWDIExport(state stockGWDIState) StockGWDIExport {
	cfg := gwdiStateConfigLens.Get(state)
	strains := F.Pipe3(
		gwdiStateStrainsLens.Get(state),
		dedupeExportStrains,
		A.Map(mapCatalogStrain),
		sortCatalogStrains,
	)
	counts := F.Pipe1(
		StockGWDICounts{},
		stockGWDICountsStrainsLens.Set(A.Size(strains)),
	)
	meta := F.Pipe5(
		StockGWDIMeta{},
		stockGWDIMetaDescLens.Set(exportStockGWDIDesc),
		stockGWDIMetaGeneratedAtLens.Set(
			formatGeneratedAt(exportCfgNowLens.Get(cfg)),
		),
		stockGWDIMetaSchemaVerLens.Set(exportSchemaVersion),
		stockGWDIMetaSourceLens.Set(
			buildExportSource(exportCfgEndpointLens.Get(cfg)),
		),
		stockGWDIMetaCountsLens.Set(counts),
	)
	return F.Pipe2(
		StockGWDIExport{},
		stockGWDIExportMetaLens.Set(meta),
		stockGWDIExportStrainsLens.Set(strains),
	)
}
