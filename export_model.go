package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"time"

	graphql "github.com/hasura/go-graphql-client"
	"github.com/urfave/cli/v3"
)

type ExportPhenotype struct {
	Phenotype string `graphql:"phenotype"`
}

type ExportDepositor struct {
	FirstName string `graphql:"first_name"`
	LastName  string `graphql:"last_name"`
}

type ExportStrain struct {
	ID              graphql.ID        `graphql:"id"`
	Label           string            `graphql:"label"`
	Summary         string            `graphql:"summary"`
	InStock         bool              `graphql:"in_stock"`
	Names           []string          `graphql:"names"`
	Genotypes       []string          `graphql:"genotypes"`
	Phenotypes      []ExportPhenotype `graphql:"phenotypes"`
	Characteristics []string          `graphql:"characteristics"`
}

type ExportPlasmid struct {
	ID               graphql.ID       `graphql:"id"`
	Name             string           `graphql:"name"`
	Summary          string           `graphql:"summary"`
	InStock          bool             `graphql:"in_stock"`
	GenbankAccession string           `graphql:"genbank_accession"`
	Depositor        *ExportDepositor `graphql:"depositor"`
}

type ExportPlasmidID struct {
	ID graphql.ID `graphql:"id"`
}

type ExportListStrainsQuery struct {
	ListStrains struct {
		NextCursor int64          `graphql:"nextCursor"`
		Strains    []ExportStrain `graphql:"strains"`
	} `graphql:"listStrains(cursor: $cursor, limit: $limit, filter: $filter)"`
}

type ExportAllPlasmidsQuery struct {
	ListPlasmids struct {
		NextCursor int64           `graphql:"nextCursor"`
		Plasmids   []ExportPlasmid `graphql:"plasmids"`
	} `graphql:"listPlasmids(cursor: $cursor, limit: $limit)"`
}

type ExportGoldenBraidIDsQuery struct {
	ListPlasmids struct {
		NextCursor int64             `graphql:"nextCursor"`
		Plasmids   []ExportPlasmidID `graphql:"plasmids"`
	} `graphql:"listPlasmids(cursor: $cursor, limit: $limit, filter: $filter)"`
}

type exportPageResult[T any] struct {
	NextCursor int64
	Items      []T
}

type ExportSource struct {
	Name    string `json:"name"`
	API     string `json:"api"`
	License string `json:"license"`
}

type StockCenterCounts struct {
	Strains      int      `json:"strains"`
	Plasmids     int      `json:"plasmids"`
	GoldenBraid  int      `json:"goldenbraid"`
	Regular      int      `json:"regular,omitempty"`
	Bacterial    int      `json:"bacterial,omitempty"`
	BacterialIDs []string `json:"bacterial_ids,omitempty"`
}

type StockCenterMeta struct {
	Description   string            `json:"description"`
	GeneratedAt   string            `json:"generated_at"`
	SchemaVersion string            `json:"schema_version"`
	Source        ExportSource      `json:"source"`
	Counts        StockCenterCounts `json:"counts"`
}

type CatalogStrain struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	InStock   bool     `json:"in_stock"`
	Summary   string   `json:"summary,omitempty"`
	Genotype  string   `json:"genotype,omitempty"`
	Phenotype string   `json:"phenotype,omitempty"`
	Names     []string `json:"names,omitempty"`
}

type CatalogPlasmid struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	InStock     bool   `json:"in_stock"`
	Description string `json:"description,omitempty"`
	Depositor   string `json:"depositor,omitempty"`
	Genbank     string `json:"genbank,omitempty"`
	GoldenBraid bool   `json:"goldenbraid,omitempty"`
}

type StockCenterExport struct {
	Meta     StockCenterMeta  `json:"_meta"`
	Strains  []CatalogStrain  `json:"strains"`
	Plasmids []CatalogPlasmid `json:"plasmids"`
}

type StockGWDICounts struct {
	Strains int `json:"strains"`
}

type StockGWDIMeta struct {
	Description   string          `json:"description"`
	GeneratedAt   string          `json:"generated_at"`
	SchemaVersion string          `json:"schema_version"`
	Source        ExportSource    `json:"source"`
	Counts        StockGWDICounts `json:"counts"`
}

type StockGWDIExport struct {
	Meta    StockGWDIMeta   `json:"_meta"`
	Strains []CatalogStrain `json:"strains"`
}

type baselinePlasmid struct {
	GoldenBraid bool `json:"goldenbraid"`
}

type baselineStockCenter struct {
	Strains  []json.RawMessage `json:"strains"`
	Plasmids []baselinePlasmid `json:"plasmids"`
}

type baselineStockGWDI struct {
	Strains []json.RawMessage `json:"strains"`
}

type countCheckSpec struct {
	Name    string
	Prev    int
	Curr    int
	MaxDrop float64
}

type exportCLIArgs struct {
	Context context.Context
	Command *cli.Command
}

type exportConfig struct {
	Ctx             context.Context
	Endpoint        string
	OutPath         string
	MaxDrop         float64
	Client          *graphql.Client
	StrainPageSize  int
	PlasmidPageSize int
	MaxAttempts     int
	BaseBackoff     time.Duration
	PageDelay       time.Duration
	Now             func() time.Time
}

type stockCenterState struct {
	Config         exportConfig
	Regular        []ExportStrain
	Bacterial      []ExportStrain
	Plasmids       []ExportPlasmid
	GoldenBraidIDs []string
	Catalog        StockCenterExport
	Encoded        []byte
}

type stockGWDIState struct {
	Config  exportConfig
	GWDI    []ExportStrain
	Catalog StockGWDIExport
	Encoded []byte
}

type atomicWriteSpec struct {
	Path string
	Data []byte
}

type atomicWriteState struct {
	Target   string
	Dir      string
	Data     []byte
	TempFile *os.File
	TempPath string
}

type strainFetchSpec struct {
	Config     exportConfig
	StrainType StrainType
}

type pageLoopState[T any] struct {
	Config exportConfig
	Cursor int
	Items  []T
}

type retryLoopState[T any] struct {
	Config  exportConfig
	Attempt int
	Op      func() (T, error)
}

const (
	exportSchemaVersion   = "1.0.0"
	exportSourceName      = "dictyBase / Dicty Stock Center"
	exportSourceLicense   = "CC BY 4.0"
	exportStockCenterDesc = "Dicty Stock Center catalog: browseable strains " +
		"(regular + bacterial) and plasmids. GWDI insertion-bank strains are in " +
		"stock_gwdi.json, searched via /api/stock-gwdi."
	exportStockGWDIDesc = "Dicty Stock Center GWDI (Genome-Wide Dictyostelium " +
		"Insertion) bank — hosted locally, searched via /api/stock-gwdi."
	defaultStrainPageSize    = 300
	defaultPlasmidPageSize   = 500
	defaultExportMaxAttempts = 5
	defaultExportBaseBackoff = 3 * time.Second
	defaultExportPageDelay   = 300 * time.Millisecond
	defaultExportHTTPTimeout = 2 * time.Minute
	defaultMaxDrop           = 0.05
	minMaxDrop               = 0.0
	maxMaxDrop               = 1.0
	exportDirPerm            = 0o750
	exportFilePerm           = 0o644
)

func newExportGraphQLClient(endpoint string) *graphql.Client {
	return graphql.NewClient(
		endpoint,
		&http.Client{Timeout: defaultExportHTTPTimeout},
	)
}

func (q *ExportListStrainsQuery) toPageResult() exportPageResult[ExportStrain] {
	return exportPageResult[ExportStrain]{
		NextCursor: q.ListStrains.NextCursor,
		Items:      q.ListStrains.Strains,
	}
}

func (q *ExportAllPlasmidsQuery) toPageResult() exportPageResult[ExportPlasmid] {
	return exportPageResult[ExportPlasmid]{
		NextCursor: q.ListPlasmids.NextCursor,
		Items:      q.ListPlasmids.Plasmids,
	}
}

func (q *ExportGoldenBraidIDsQuery) toPageResult() exportPageResult[ExportPlasmidID] {
	return exportPageResult[ExportPlasmidID]{
		NextCursor: q.ListPlasmids.NextCursor,
		Items:      q.ListPlasmids.Plasmids,
	}
}
