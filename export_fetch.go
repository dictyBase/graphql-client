package main

import (
	"context"
	"time"

	A "github.com/IBM/fp-go/v2/array"
	E "github.com/IBM/fp-go/v2/either"
	F "github.com/IBM/fp-go/v2/function"
	IOE "github.com/IBM/fp-go/v2/ioeither"
	N "github.com/IBM/fp-go/v2/number"
	O "github.com/IBM/fp-go/v2/option"
	P "github.com/IBM/fp-go/v2/predicate"
	"github.com/IBM/fp-go/v2/tailrec"

	predarrays "github.com/dictyBase/fp-go-loom/predicate/array"
)

func sleepWithContext(
	ctx context.Context,
	delay time.Duration,
) IOE.IOEither[error, struct{}] {
	return IOE.TryCatchError(func() (struct{}, error) {
		if delay <= 0 {
			return struct{}{}, ctx.Err()
		}
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return struct{}{}, ctx.Err()
		case <-timer.C:
			return struct{}{}, nil
		}
	})
}

func makeRetryState[T any](
	cfg exportConfig,
	op func() (T, error),
) retryLoopState[T] {
	return F.Pipe3(
		retryLoopState[T]{},
		retryCfgLens[T]().Set(cfg),
		retryAttemptLens[T]().Set(1),
		retryOpLens[T]().Set(op),
	)
}

func nextRetryState[T any](st retryLoopState[T]) retryLoopState[T] {
	return F.Pipe1(
		st,
		retryAttemptLens[T]().Set(retryAttemptLens[T]().Get(st)+1),
	)
}

func canRetry[T any](st retryLoopState[T]) bool {
	cfg := retryCfgLens[T]().Get(st)
	return retryAttemptLens[T]().Get(st) < exportCfgMaxAttemptsLens.Get(cfg) &&
		exportCfgCtxLens.Get(cfg).Err() == nil
}

func waitRetryBackoff[T any](
	st retryLoopState[T],
) IOE.IOEither[error, struct{}] {
	cfg := retryCfgLens[T]().Get(st)
	delay := exportCfgBaseBackoffLens.Get(cfg) *
		time.Duration(retryAttemptLens[T]().Get(st))
	return sleepWithContext(exportCfgCtxLens.Get(cfg), delay)
}

func handleRetryFailure[T any](
	st retryLoopState[T],
	err error,
) IOE.IOEither[error, tailrec.Trampoline[retryLoopState[T], T]] {
	return F.Pipe3(
		IOE.Of[error](st),
		IOE.ChainEitherK(E.FromPredicate(
			canRetry[T],
			F.Constant1[retryLoopState[T]](wrapGraphQLQueryErr(err)),
		)),
		IOE.Chain(waitRetryBackoff[T]),
		IOE.Map[error](
			F.Constant1[struct{}](tailrec.Bounce[T](nextRetryState(st))),
		),
	)
}

func retryStep[T any](
	st retryLoopState[T],
) IOE.IOEither[error, tailrec.Trampoline[retryLoopState[T], T]] {
	return F.Pipe2(
		IOE.TryCatchError(retryOpLens[T]().Get(st)),
		IOE.Map[error](tailrec.Land[retryLoopState[T], T]),
		IOE.OrElse(F.Bind1st(handleRetryFailure[T], st)),
	)
}

func retryQuery[T any](
	cfg exportConfig,
	op func() (T, error),
) IOE.IOEither[error, T] {
	return F.Pipe1(
		makeRetryState(cfg, op),
		IOE.TailRec(retryStep[T]),
	)
}

func makePageLoopState[T any](cfg exportConfig) pageLoopState[T] {
	return F.Pipe1(
		pageLoopState[T]{},
		pageCfgLens[T]().Set(cfg),
	)
}

func pageResultNextCursor[T any](page exportPageResult[T]) int64 {
	return page.NextCursor
}

func pageResultItems[T any](page exportPageResult[T]) []T {
	return page.Items
}

func hasNextPagePred[T any]() P.Predicate[exportPageResult[T]] {
	return F.Pipe1(
		F.Pipe1(
			N.MoreThan(int64(0)),
			P.ContraMap(pageResultNextCursor[T]),
		),
		P.And(F.Pipe1(
			predarrays.IsNonEmpty[T](),
			P.ContraMap(pageResultItems[T]),
		)),
	)
}

func continuePaging[T any](
	st pageLoopState[T],
	page exportPageResult[T],
) IOE.IOEither[error, tailrec.Trampoline[pageLoopState[T], []T]] {
	cfg := pageCfgLens[T]().Get(st)
	nextSt := F.Pipe1(st, pageCursorLens[T]().Set(int(page.NextCursor)))
	return F.Pipe1(
		sleepWithContext(
			exportCfgCtxLens.Get(cfg),
			exportCfgPageDelayLens.Get(cfg),
		),
		IOE.Map[error](F.Constant1[struct{}](tailrec.Bounce[[]T](nextSt))),
	)
}

func stopPaging[T any](
	combined []T,
) IOE.IOEither[error, tailrec.Trampoline[pageLoopState[T], []T]] {
	return IOE.Of[error](tailrec.Land[pageLoopState[T]](combined))
}

func advancePageState[T any](
	st pageLoopState[T],
	page exportPageResult[T],
) IOE.IOEither[error, tailrec.Trampoline[pageLoopState[T], []T]] {
	combined := A.ArrayConcatAll(pageItemsLens[T]().Get(st), page.Items)
	updated := F.Pipe1(st, pageItemsLens[T]().Set(combined))
	return F.Pipe2(
		page,
		O.FromPredicate(hasNextPagePred[T]()),
		O.Fold(
			F.Constant(stopPaging(combined)),
			F.Bind1st(continuePaging[T], updated),
		),
	)
}

func fetchAllPages[T any](
	cfg exportConfig,
	fetchPage func(int) IOE.IOEither[error, exportPageResult[T]],
) IOE.IOEither[error, []T] {
	return F.Pipe1(
		makePageLoopState[T](cfg),
		IOE.TailRec(F.Bind1st(pageStep[T], fetchPage)),
	)
}

func pageStep[T any](
	fetchPage func(int) IOE.IOEither[error, exportPageResult[T]],
	st pageLoopState[T],
) IOE.IOEither[error, tailrec.Trampoline[pageLoopState[T], []T]] {
	return F.Pipe2(
		pageCursorLens[T]().Get(st),
		fetchPage,
		IOE.Chain(F.Bind1st(advancePageState[T], st)),
	)
}

func makeStrainFetchSpec(
	cfg exportConfig,
	strainType StrainType,
) strainFetchSpec {
	return F.Pipe2(
		strainFetchSpec{},
		strainFetchCfgLens.Set(cfg),
		strainFetchTypeLens.Set(strainType),
	)
}

func fetchStrainPage(
	spec strainFetchSpec,
	cursor int,
) IOE.IOEither[error, exportPageResult[ExportStrain]] {
	cfg := strainFetchCfgLens.Get(spec)
	filter := F.Pipe1(
		StrainListFilter{},
		strainFilterTypeLens.Set(strainFetchTypeLens.Get(spec)),
	)
	return F.Pipe1(
		retryQuery(cfg, func() (*ExportListStrainsQuery, error) {
			query := new(ExportListStrainsQuery)
			return query, cfg.Client.Query(cfg.Ctx, query, map[string]any{
				gqlVarCursor: cursor,
				flagLimit:    cfg.StrainPageSize,
				gqlVarFilter: filter,
			})
		}),
		IOE.Map[error]((*ExportListStrainsQuery).toPageResult),
	)
}

func fetchExportStrains(
	strainType StrainType,
	cfg exportConfig,
) IOE.IOEither[error, []ExportStrain] {
	return fetchAllPages(
		cfg,
		F.Bind1st(fetchStrainPage, makeStrainFetchSpec(cfg, strainType)),
	)
}

func fetchPlasmidPage(
	cfg exportConfig,
	cursor int,
) IOE.IOEither[error, exportPageResult[ExportPlasmid]] {
	return F.Pipe1(
		retryQuery(cfg, func() (*ExportAllPlasmidsQuery, error) {
			query := new(ExportAllPlasmidsQuery)
			return query, cfg.Client.Query(cfg.Ctx, query, map[string]any{
				gqlVarCursor: cursor,
				flagLimit:    cfg.PlasmidPageSize,
			})
		}),
		IOE.Map[error]((*ExportAllPlasmidsQuery).toPageResult),
	)
}

// fp-go:allow-trivial-delegate domain operation binding plasmid page fetcher to cursor pagination
func fetchExportPlasmids(
	cfg exportConfig,
) IOE.IOEither[error, []ExportPlasmid] {
	return fetchAllPages(cfg, F.Bind1st(fetchPlasmidPage, cfg))
}

func fetchGoldenBraidPage(
	cfg exportConfig,
	cursor int,
) IOE.IOEither[error, exportPageResult[ExportPlasmidID]] {
	filter := F.Pipe1(
		PlasmidListFilter{},
		plasmidFilterTypeLens.Set(PlasmidTypeGoldenBraid),
	)
	return F.Pipe1(
		retryQuery(cfg, func() (*ExportGoldenBraidIDsQuery, error) {
			query := new(ExportGoldenBraidIDsQuery)
			return query, cfg.Client.Query(cfg.Ctx, query, map[string]any{
				gqlVarCursor: cursor,
				flagLimit:    cfg.PlasmidPageSize,
				gqlVarFilter: filter,
			})
		}),
		IOE.Map[error]((*ExportGoldenBraidIDsQuery).toPageResult),
	)
}

func extractExportPlasmidID(item ExportPlasmidID) string {
	return string(item.ID)
}

// fp-go:allow-trivial-delegate domain operation fetching and extracting GoldenBraid plasmid ids
func fetchGoldenBraidIDs(cfg exportConfig) IOE.IOEither[error, []string] {
	return F.Pipe1(
		fetchAllPages(cfg, F.Bind1st(fetchGoldenBraidPage, cfg)),
		IOE.Map[error](A.Map(extractExportPlasmidID)),
	)
}
