package main

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	E "github.com/IBM/fp-go/v2/either"
	graphql "github.com/hasura/go-graphql-client"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	ioeutils "github.com/dictyBase/fp-go-loom/ioeitherutils"
	"github.com/dictyBase/fp-go-loom/pipelinecheck"
)

const (
	testEndpointDictyCR = "https://graphql.dictycr.org/graphql"
	testGeneratedAt     = "2026-12-18T06:00:00Z"
	testGammaLabel      = "γS13"
	testStrainID1       = "DBS0000001"
	testStrainID3       = "DBS0000003"
	testPlasmidID1      = "DBP0000001"
	testAxenicTerm      = "axenic"
	testKlebsiellaLabel = "Klebsiella"
	testSynonym1        = "syn1"
	testFilePerm        = 0o600
)

func TestCleanPlainText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "decodes numeric HTML entity",
			input: "&#947;S13",
			want:  testGammaLabel,
		},
		{
			name:  "decodes double-escaped HTML entity",
			input: "&amp;gamma;S13",
			want:  testGammaLabel,
		},
		{
			name:  "strips inline HTML tags",
			input: "<i>Dictyostelium</i> <sup>2+</sup> <u>mutant</u>",
			want:  "Dictyostelium 2+ mutant",
		},
		{
			name:  "preserves mathematical less-than",
			input: "size < 5 um",
			want:  "size < 5 um",
		},
		{
			name:  "strips HTML comments and trims whitespace",
			input: "  <!-- note --> axenic  ",
			want:  testAxenicTerm,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tt.want, cleanPlainText(tt.input))
		})
	}
}

func TestMapCatalogStrain(t *testing.T) {
	t.Parallel()

	t.Run("maps all fields with cleaning, dedupe, and label exclusion", func(t *testing.T) {
		t.Parallel()
		raw := ExportStrain{
			ID:      "DBS0238532",
			Label:   "&#947;S13",
			Summary: "  line one\n\t<i>line two</i>  ",
			InStock: false,
			Genotypes: []string{
				"axeA1",
				"",
				"<i>gS13-</i>",
			},
			Phenotypes: []ExportPhenotype{
				{Phenotype: "abolished cytokinesis"},
				{Phenotype: "small fruiting body"},
				{Phenotype: "abolished cytokinesis"},
			},
			Characteristics: []string{
				"small fruiting body",
				testAxenicTerm,
				testAxenicTerm,
			},
			Names: []string{
				testGammaLabel,
				testSynonym1,
				"<i>syn2</i>",
				testSynonym1,
				"",
			},
		}

		got := mapCatalogStrain(raw)
		require.Equal(t, "DBS0238532", got.ID)
		require.Equal(t, testGammaLabel, got.Label)
		require.False(t, got.InStock)
		require.Equal(t, "line one line two", got.Summary)
		require.Equal(t, "axeA1; gS13-", got.Genotype)
		require.Equal(
			t,
			"abolished cytokinesis · small fruiting body · axenic",
			got.Phenotype,
		)
		require.Equal(t, []string{testSynonym1, "syn2"}, got.Names)

		data, err := E.Unwrap(encodeCatalogJSON(got))
		require.NoError(t, err)
		require.Contains(t, string(data), `"in_stock":false`)
	})

	t.Run("falls back label to id and omits empty optional fields", func(t *testing.T) {
		t.Parallel()
		raw := ExportStrain{
			ID:      "DBS0350001",
			Label:   "<i></i>",
			InStock: true,
		}

		got := mapCatalogStrain(raw)
		require.Equal(t, "DBS0350001", got.Label)
		data, err := E.Unwrap(encodeCatalogJSON(got))
		require.NoError(t, err)

		var m map[string]any
		require.NoError(t, json.Unmarshal(data, &m))
		require.Equal(t, "DBS0350001", m["id"])
		require.Equal(t, "DBS0350001", m["label"])
		require.Equal(t, true, m["in_stock"])
		require.NotContains(t, m, "summary")
		require.NotContains(t, m, "genotype")
		require.NotContains(t, m, "phenotype")
		require.NotContains(t, m, "names")
	})
}

func TestMapCatalogPlasmid(t *testing.T) {
	t.Parallel()

	gbSet := buildGoldenBraidSet([]string{"DBP0000502"})

	t.Run("maps GoldenBraid plasmid and full-name last_name rule", func(t *testing.T) {
		t.Parallel()
		raw := ExportPlasmid{
			ID:               "DBP0000502",
			Name:             "p(Myc)<sub>2</sub>-apm1",
			Summary:          "vector\n  for   <i>expression</i> &amp; tagging",
			InStock:          true,
			GenbankAccession: "  AB123456  ",
			Depositor: &ExportDepositor{
				FirstName: "Ignored",
				LastName:  "Jane   Doe",
			},
		}

		got := mapCatalogPlasmid(gbSet, raw)
		require.Equal(t, "DBP0000502", got.ID)
		require.Equal(t, "p(Myc)2-apm1", got.Name)
		require.Equal(t, "vector for expression & tagging", got.Description)
		require.Equal(t, "Jane Doe", got.Depositor)
		require.Equal(t, "AB123456", got.Genbank)
		require.True(t, got.GoldenBraid)

		data, err := E.Unwrap(encodeCatalogJSON(got))
		require.NoError(t, err)
		require.Contains(t, string(data), `"goldenbraid":true`)
		require.Contains(t, string(data), "expression & tagging")
	})

	t.Run("joins first and last name and omits goldenbraid when false", func(t *testing.T) {
		t.Parallel()
		raw := ExportPlasmid{
			ID:      "DBP0000503",
			Name:    "",
			InStock: false,
			Depositor: &ExportDepositor{
				FirstName: "Ada",
				LastName:  "Lovelace",
			},
		}

		got := mapCatalogPlasmid(gbSet, raw)
		require.Equal(t, "DBP0000503", got.Name)
		require.Equal(t, "Ada Lovelace", got.Depositor)
		require.False(t, got.GoldenBraid)

		data, err := E.Unwrap(encodeCatalogJSON(got))
		require.NoError(t, err)
		var m map[string]any
		require.NoError(t, json.Unmarshal(data, &m))
		require.NotContains(t, m, "goldenbraid")
		require.NotContains(t, m, "description")
		require.NotContains(t, m, "genbank")
	})

	t.Run("handles nil depositor cleanly", func(t *testing.T) {
		t.Parallel()
		raw := ExportPlasmid{
			ID:        "DBP0000504",
			Name:      "pDM304",
			InStock:   true,
			Depositor: nil,
		}
		got := mapCatalogPlasmid(gbSet, raw)
		require.Empty(t, got.Depositor)
	})
}

func TestBuildStockCenterExportAndSchema(t *testing.T) {
	t.Parallel()

	fixedTime := func() time.Time {
		return time.Date(2026, 12, 18, 6, 0, 0, 0, time.UTC)
	}
	state := stockCenterState{
		Config: exportConfig{
			Endpoint: testEndpointDictyCR,
			Now:      fixedTime,
		},
		Regular: []ExportStrain{
			{ID: "DBS0000002", Label: "zeta", InStock: true},
			{ID: testStrainID3, Label: testKlebsiellaLabel, InStock: true},
		},
		Bacterial: []ExportStrain{
			{ID: testStrainID3, Label: testKlebsiellaLabel, InStock: true},
			{ID: testStrainID1, Label: "Alpha", InStock: false},
		},
		Plasmids: []ExportPlasmid{
			{ID: "DBP0000002", Name: "pZebra", InStock: true},
			{ID: testPlasmidID1, Name: "palpha", InStock: true},
		},
		GoldenBraidIDs: []string{testPlasmidID1},
	}

	catalog := buildStockCenterExport(state)
	require.Equal(t, exportSchemaVersion, catalog.Meta.SchemaVersion)
	require.Equal(t, testGeneratedAt, catalog.Meta.GeneratedAt)
	require.Equal(t, testEndpointDictyCR, catalog.Meta.Source.API)
	require.Equal(t, 3, catalog.Meta.Counts.Strains)
	require.Equal(t, 2, catalog.Meta.Counts.Plasmids)
	require.Equal(t, 1, catalog.Meta.Counts.GoldenBraid)
	require.Equal(t, 2, catalog.Meta.Counts.Regular)
	require.Equal(t, 2, catalog.Meta.Counts.Bacterial)
	require.Equal(
		t,
		[]string{testStrainID1, testStrainID3},
		catalog.Meta.Counts.BacterialIDs,
	)

	require.Equal(t, []string{"Alpha", testKlebsiellaLabel, "zeta"}, []string{
		catalog.Strains[0].Label,
		catalog.Strains[1].Label,
		catalog.Strains[2].Label,
	})
	require.Equal(t, []string{"palpha", "pZebra"}, []string{
		catalog.Plasmids[0].Name,
		catalog.Plasmids[1].Name,
	})

	_, invErr := E.Unwrap(ValidateStockCenterInvariants(catalog))
	require.NoError(t, invErr)

	encoded, encErr := E.Unwrap(encodeCatalogJSON(catalog))
	require.NoError(t, encErr)

	_, schErr := E.Unwrap(validateStockCenterSchema(encoded))
	require.NoError(t, schErr)
}

func TestBuildStockGWDIExportAndSchema(t *testing.T) {
	t.Parallel()

	fixedTime := func() time.Time {
		return time.Date(2026, 12, 18, 6, 0, 0, 0, time.UTC)
	}
	state := stockGWDIState{
		Config: exportConfig{
			Endpoint: testEndpointDictyCR,
			Now:      fixedTime,
		},
		GWDI: []ExportStrain{
			{ID: "DBS0391520", Label: "[smp3]-", Summary: "nearest gene smp3", InStock: true},
			{ID: "DBS0388238", Label: "AX4-gwdi", InStock: true},
			{ID: "DBS0391520", Label: "[smp3]-", InStock: true},
		},
	}

	catalog := buildStockGWDIExport(state)
	require.Equal(t, 2, catalog.Meta.Counts.Strains)
	require.Equal(t, "[smp3]-", catalog.Strains[0].Label)
	require.Equal(t, "AX4-gwdi", catalog.Strains[1].Label)

	_, invErr := E.Unwrap(ValidateStockGWDIInvariants(catalog))
	require.NoError(t, invErr)

	encoded, encErr := E.Unwrap(encodeCatalogJSON(catalog))
	require.NoError(t, encErr)

	_, schErr := E.Unwrap(validateStockGWDISchema(encoded))
	require.NoError(t, schErr)
}

func TestSchemaAndInvariantRejections(t *testing.T) {
	t.Parallel()

	t.Run("schema rejects leftover HTML tag", func(t *testing.T) {
		t.Parallel()
		bad := StockGWDIExport{
			Meta: StockGWDIMeta{
				Description:   "test",
				GeneratedAt:   testGeneratedAt,
				SchemaVersion: exportSchemaVersion,
				Source: ExportSource{
					Name:    "dictyBase",
					API:     testEndpointDictyCR,
					License: exportSourceLicense,
				},
				Counts: StockGWDICounts{Strains: 1},
			},
			Strains: []CatalogStrain{
				{ID: testStrainID1, Label: "<i>bad</i>", InStock: true},
			},
		}
		raw, err := E.Unwrap(encodeCatalogJSON(bad))
		require.NoError(t, err)
		_, schErr := E.Unwrap(validateStockGWDISchema(raw))
		require.Error(t, schErr)
	})

	t.Run("schema rejects invalid strain id", func(t *testing.T) {
		t.Parallel()
		bad := StockGWDIExport{
			Meta: StockGWDIMeta{
				Description:   "test",
				GeneratedAt:   testGeneratedAt,
				SchemaVersion: exportSchemaVersion,
				Source: ExportSource{
					Name:    "dictyBase",
					API:     testEndpointDictyCR,
					License: exportSourceLicense,
				},
				Counts: StockGWDICounts{Strains: 1},
			},
			Strains: []CatalogStrain{
				{ID: "BAD123", Label: "ok", InStock: true},
			},
		}
		raw, err := E.Unwrap(encodeCatalogJSON(bad))
		require.NoError(t, err)
		_, schErr := E.Unwrap(validateStockGWDISchema(raw))
		require.Error(t, schErr)
	})

	t.Run("invariants reject count mismatch and duplicate ids", func(t *testing.T) {
		t.Parallel()
		mismatch := StockGWDIExport{
			Meta: StockGWDIMeta{Counts: StockGWDICounts{Strains: 2}},
			Strains: []CatalogStrain{
				{ID: testStrainID1, Label: "a", InStock: true},
			},
		}
		_, err := E.Unwrap(ValidateStockGWDIInvariants(mismatch))
		require.Error(t, err)
		require.Contains(t, err.Error(), "mismatch")

		dup := StockGWDIExport{
			Meta: StockGWDIMeta{Counts: StockGWDICounts{Strains: 2}},
			Strains: []CatalogStrain{
				{ID: testStrainID1, Label: "a", InStock: true},
				{ID: testStrainID1, Label: "b", InStock: true},
			},
		}
		_, err = E.Unwrap(ValidateStockGWDIInvariants(dup))
		require.Error(t, err)
		require.Contains(t, err.Error(), "duplicate")
	})
}

func TestShrinkGuard(t *testing.T) {
	t.Parallel()

	t.Run("within max-drop threshold passes", func(t *testing.T) {
		t.Parallel()
		spec := makeCountCheckSpec("strains", 100, 95, 0.05)
		_, err := E.Unwrap(checkCountDrop(spec))
		require.NoError(t, err)
	})

	t.Run("exceeding max-drop threshold fails", func(t *testing.T) {
		t.Parallel()
		spec := makeCountCheckSpec("strains", 100, 94, 0.05)
		_, err := E.Unwrap(checkCountDrop(spec))
		require.Error(t, err)
		require.Contains(t, err.Error(), "strains count dropped from 100 to 94")
	})

	t.Run("invalid max-drop values rejected", func(t *testing.T) {
		t.Parallel()
		require.False(t, isValidMaxDrop(-0.01))
		require.False(t, isValidMaxDrop(1.01))
		require.False(t, isValidMaxDrop(math.NaN()))
		require.True(t, isValidMaxDrop(0.0))
		require.True(t, isValidMaxDrop(0.05))
		require.True(t, isValidMaxDrop(1.0))
	})
}

func newStockCenterTestServer(
	t *testing.T,
	regHits *atomic.Int32,
) *httptest.Server {
	t.Helper()
	return httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req struct {
				Query     string         `json:"query"`
				Variables map[string]any `json:"variables"`
			}
			require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
			require.Contains(t, req.Query, "$cursor:Int!")
			require.Contains(t, req.Query, "$limit:Int!")
			cursor := int(req.Variables["cursor"].(float64))
			w.Header().Set("Content-Type", "application/json")
			writeStockCenterMockResponse(w, req.Query, req.Variables, cursor, regHits)
		}),
	)
}

func writeStockCenterMockResponse(
	w http.ResponseWriter,
	query string,
	vars map[string]any,
	cursor int,
	regHits *atomic.Int32,
) {
	switch {
	case strings.Contains(query, "listStrains"):
		filter := vars["filter"].(map[string]any)
		switch filter["strain_type"] {
		case "REGULAR":
			if regHits.Add(1) == 1 {
				http.Error(w, "bad gateway", http.StatusBadGateway)
				return
			}
			if cursor == 0 {
				_, _ = w.Write([]byte(
					`{"data":{"listStrains":{"nextCursor":10,"strains":[` +
						`{"id":"DBS0000001","label":"AX4","summary":"wild type","in_stock":true,` +
						`"names":["AX-4"],"genotypes":["axeA1"],"phenotypes":[{"phenotype":"wild type"}],` +
						`"characteristics":["axenic"]},` +
						`{"id":"DBS0000004","label":"null-strain","summary":null,"in_stock":false,` +
						`"names":null,"genotypes":null,"phenotypes":null,"characteristics":null}]}}}`,
				))
				return
			}
			_, _ = w.Write([]byte(
				`{"data":{"listStrains":{"nextCursor":0,"strains":[` +
					`{"id":"DBS0000002","label":"Klebsiella","in_stock":true}]}}}`,
			))
		case "BACTERIAL":
			_, _ = w.Write([]byte(
				`{"data":{"listStrains":{"nextCursor":0,"strains":[` +
					`{"id":"DBS0000002","label":"Klebsiella","in_stock":true}]}}}`,
			))
		}
	case strings.Contains(query, "GOLDEN_BRAID") || vars["filter"] != nil:
		_, _ = w.Write([]byte(
			`{"data":{"listPlasmids":{"nextCursor":0,"plasmids":[{"id":"DBP0000001"}]}}}`,
		))
	default:
		_, _ = w.Write([]byte(
			`{"data":{"listPlasmids":{"nextCursor":0,"plasmids":[` +
				`{"id":"DBP0000001","name":"pGB1","summary":"gb vec","in_stock":true,` +
				`"genbank_accession":"AB123456","depositor":{"first_name":"Jane","last_name":"Doe"}},` +
				`{"id":"DBP0000002","name":"pDM304","summary":null,"in_stock":false,` +
				`"genbank_accession":null,"depositor":null}]}}}`,
		))
	}
}

func TestExportStockCenterEndToEndWithPaginationAndRetry(t *testing.T) {
	t.Parallel()

	var regHits atomic.Int32
	srv := newStockCenterTestServer(t, &regHits)
	defer srv.Close()

	outPath := filepath.Join(t.TempDir(), "stock_center.json")
	cfg := exportConfig{
		Ctx:             context.Background(),
		Endpoint:        srv.URL,
		OutPath:         outPath,
		MaxDrop:         0.05,
		Client:          graphql.NewClient(srv.URL, nil),
		StrainPageSize:  1,
		PlasmidPageSize: 10,
		MaxAttempts:     3,
		BaseBackoff:     time.Millisecond,
		PageDelay:       time.Millisecond,
		Now:             time.Now,
	}

	writtenPath, err := E.Unwrap(ioeutils.ToEither(runStockCenterExport(cfg)))
	require.NoError(t, err)
	require.Equal(t, outPath, writtenPath)
	require.GreaterOrEqual(t, regHits.Load(), int32(2))

	raw, readErr := os.ReadFile(outPath)
	require.NoError(t, readErr)
	_, schErr := E.Unwrap(validateStockCenterSchema(raw))
	require.NoError(t, schErr)

	var out StockCenterExport
	require.NoError(t, json.Unmarshal(raw, &out))
	require.Equal(t, 3, out.Meta.Counts.Strains)
	require.Equal(t, 2, out.Meta.Counts.Plasmids)
	require.Equal(t, 1, out.Meta.Counts.GoldenBraid)
	require.Equal(t, "Jane Doe", out.Plasmids[1].Depositor)
	require.Equal(t, "AB123456", out.Plasmids[1].Genbank)
	require.True(t, out.Plasmids[1].GoldenBraid)
}

func TestExportPaginationStopsOnEmptyPageWithNonZeroCursor(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	srv := httptest.NewServer(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if calls.Add(1) == 1 {
				_, _ = w.Write([]byte(
					`{"data":{"listStrains":{"nextCursor":42,"strains":[` +
						`{"id":"DBS0391520","label":"GWDI_1","in_stock":true}]}}}`,
				))
				return
			}
			_, _ = w.Write([]byte(
				`{"data":{"listStrains":{"nextCursor":99,"strains":[]}}}`,
			))
		}),
	)
	defer srv.Close()

	outPath := filepath.Join(t.TempDir(), "stock_gwdi.json")
	cfg := exportConfig{
		Ctx:             context.Background(),
		Endpoint:        srv.URL,
		OutPath:         outPath,
		MaxDrop:         0.05,
		Client:          graphql.NewClient(srv.URL, nil),
		StrainPageSize:  1,
		PlasmidPageSize: 10,
		MaxAttempts:     2,
		BaseBackoff:     time.Millisecond,
		PageDelay:       time.Millisecond,
		Now:             time.Now,
	}

	_, err := E.Unwrap(ioeutils.ToEither(runStockGWDIExport(cfg)))
	require.NoError(t, err)
	require.Equal(t, int32(2), calls.Load())
}

func TestExportCorruptBaselineAndGoldenBraidDropFail(t *testing.T) {
	t.Parallel()

	var regHits atomic.Int32
	regHits.Store(1)
	srv := newStockCenterTestServer(t, &regHits)
	t.Cleanup(srv.Close)

	t.Run("corrupt baseline json fails and preserves file", func(t *testing.T) {
		t.Parallel()
		outPath := filepath.Join(t.TempDir(), "stock_center.json")
		corrupt := []byte(`{not-valid-json`)
		require.NoError(t, os.WriteFile(outPath, corrupt, testFilePerm))

		cfg := exportConfig{
			Ctx:             context.Background(),
			Endpoint:        srv.URL,
			OutPath:         outPath,
			MaxDrop:         0.05,
			Client:          graphql.NewClient(srv.URL, nil),
			StrainPageSize:  10,
			PlasmidPageSize: 10,
			MaxAttempts:     2,
			BaseBackoff:     time.Millisecond,
			PageDelay:       time.Millisecond,
			Now:             time.Now,
		}
		_, err := E.Unwrap(ioeutils.ToEither(runStockCenterExport(cfg)))
		require.Error(t, err)
		after, readErr := os.ReadFile(outPath)
		require.NoError(t, readErr)
		require.Equal(t, corrupt, after)
	})

	t.Run("goldenbraid count drop fails even when total plasmids unchanged", func(t *testing.T) {
		t.Parallel()
		outPath := filepath.Join(t.TempDir(), "stock_center.json")
		baseline := []byte(
			`{"strains":[{},{},{}],"plasmids":[{"goldenbraid":true},{"goldenbraid":true}]}`,
		)
		require.NoError(t, os.WriteFile(outPath, baseline, testFilePerm))

		cfg := exportConfig{
			Ctx:             context.Background(),
			Endpoint:        srv.URL,
			OutPath:         outPath,
			MaxDrop:         0.05,
			Client:          graphql.NewClient(srv.URL, nil),
			StrainPageSize:  10,
			PlasmidPageSize: 10,
			MaxAttempts:     2,
			BaseBackoff:     time.Millisecond,
			PageDelay:       time.Millisecond,
			Now:             time.Now,
		}
		_, err := E.Unwrap(ioeutils.ToEither(runStockCenterExport(cfg)))
		require.Error(t, err)
		require.Contains(t, err.Error(), "goldenbraid count dropped from 2 to 1")
		after, readErr := os.ReadFile(outPath)
		require.NoError(t, readErr)
		require.Equal(t, baseline, after)
	})
}

func TestExportStockGWDIEndToEndAndAtomicFailurePreservesExisting(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Variables map[string]any `json:"variables"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		cursor := int(req.Variables["cursor"].(float64))
		w.Header().Set("Content-Type", "application/json")
		if cursor == 0 {
			_, _ = w.Write(
				[]byte(
					`{"data":{"listStrains":{"nextCursor":5,"strains":[{"id":"DBS0391520","label":"[smp3]-","in_stock":true}]}}}`,
				),
			)
			return
		}
		_, _ = w.Write(
			[]byte(
				`{"data":{"listStrains":{"nextCursor":0,"strains":[{"id":"DBS0388238","label":"GWDI_1","in_stock":true}]}}}`,
			),
		)
	}))
	defer srv.Close()

	dir := t.TempDir()
	outPath := filepath.Join(dir, "stock_gwdi.json")
	cfg := exportConfig{
		Ctx:             context.Background(),
		Endpoint:        srv.URL,
		OutPath:         outPath,
		MaxDrop:         0.05,
		Client:          graphql.NewClient(srv.URL, nil),
		StrainPageSize:  1,
		PlasmidPageSize: 10,
		MaxAttempts:     2,
		BaseBackoff:     time.Millisecond,
		PageDelay:       time.Millisecond,
		Now:             time.Now,
	}

	_, err := E.Unwrap(ioeutils.ToEither(runStockGWDIExport(cfg)))
	require.NoError(t, err)

	// Now seed a baseline with 100 strains and verify shrink guard fails
	// while preserving the existing file byte-for-byte.
	baseline := map[string]any{
		"strains": make([]map[string]any, 100),
	}
	sentinelBytes, err := json.Marshal(baseline)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(outPath, sentinelBytes, testFilePerm))

	_, shrinkErr := E.Unwrap(ioeutils.ToEither(runStockGWDIExport(cfg)))
	require.Error(t, shrinkErr)
	require.Contains(t, shrinkErr.Error(), "strains count dropped from 100 to 2")

	afterBytes, readErr := os.ReadFile(outPath)
	require.NoError(t, readErr)
	require.Equal(t, sentinelBytes, afterBytes)

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func TestExportCLIFlagValidation(t *testing.T) {
	t.Parallel()

	app := &cli.Command{
		Name: "graphql-client",
		Commands: []*cli.Command{
			newExportStockCenterCommand(),
			newExportStockGWDICommand(),
		},
	}

	err := app.Run(context.Background(), []string{
		"graphql-client",
		"export-stock-gwdi",
		"--out", filepath.Join(t.TempDir(), "out.json"),
		"--max-drop", "1.5",
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "max-drop")
}

func TestExportFailureOnExhausted502PreservesExisting(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "bad gateway", http.StatusBadGateway)
	}))
	defer srv.Close()

	dir := t.TempDir()
	outPath := filepath.Join(dir, "stock_gwdi.json")
	sentinel := []byte(`{"sentinel":true}`)
	require.NoError(t, os.WriteFile(outPath, sentinel, testFilePerm))

	cfg := exportConfig{
		Ctx:             context.Background(),
		Endpoint:        srv.URL,
		OutPath:         outPath,
		MaxDrop:         0.05,
		Client:          graphql.NewClient(srv.URL, nil),
		StrainPageSize:  10,
		PlasmidPageSize: 10,
		MaxAttempts:     2,
		BaseBackoff:     time.Millisecond,
		PageDelay:       time.Millisecond,
		Now:             time.Now,
	}

	_, err := E.Unwrap(ioeutils.ToEither(runStockGWDIExport(cfg)))
	require.Error(t, err)

	after, readErr := os.ReadFile(outPath)
	require.NoError(t, readErr)
	require.Equal(t, sentinel, after)
}

func assertNoExportViolations(
	t *testing.T,
	label string,
	vs []pipelinecheck.Violation,
) {
	t.Helper()
	for _, v := range vs {
		if strings.HasPrefix(filepath.Base(v.Position.Filename), "export") {
			t.Errorf("%s: %s: %s", label, v.Position, v.Message)
		}
	}
}

func TestPipelineCheckExportEntrypoints(t *testing.T) {
	t.Parallel()

	cfg := pipelinecheck.Config{
		Roots: []string{"."},
		IsEntrypoint: func(name string) bool {
			return strings.HasPrefix(name, "RunExport") ||
				strings.HasPrefix(name, "runStock")
		},
		RequirePointFreeSeed:      true,
		RequirePointFreeBranching: true,
		TerminalFunctions:         []string{"writeFileAtomic", "commitTempFile"},
	}
	pipelinecheck.Require(t, cfg)
	pipelinecheck.RequireTerminalEffect(t, cfg)

	strictCfg := cfg
	strictCfg.RequireTrivialDelegate = true
	delegateVs, err := pipelinecheck.Check(strictCfg)
	require.NoError(t, err)
	assertNoExportViolations(t, "RequireTrivialDelegate", delegateVs)

	loopVs, err := pipelinecheck.CheckNoImperativeLoop(strictCfg)
	require.NoError(t, err)
	assertNoExportViolations(t, "CheckNoImperativeLoop", loopVs)

	branchVs, err := pipelinecheck.CheckNoImperativeBranch(strictCfg)
	require.NoError(t, err)
	assertNoExportViolations(t, "CheckNoImperativeBranch", branchVs)
}
