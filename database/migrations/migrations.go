package migrations

import (
	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/session"
)

var All = []db.Migration{
	{Name: "0001_01_01_000001_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000002_create_sessions_table", Run: session.CreateTable},
	{Name: "0001_01_01_000003_create_cache_table", Run: cache.CreateTables},
	{Name: "2026_12_03_000001_create_s3_profiles_table", Run: createS3ProfilesTable},
	{Name: "2026_12_03_000002_create_data_sources_table", Run: createDataSourcesTable},
	{Name: "2026_12_03_000003_create_query_histories_table", Run: createQueryHistoriesTable},
	{Name: "2026_12_04_000001_create_uc_connections_table", Run: createUCConnectionsTable},
	{Name: "2026_12_04_000002_create_workspaces_and_assets_tables", Run: createWorkspacesAndAssetsTables},
	{Name: "2026_12_04_000003_create_notebooks_table", Run: createNotebooksTable},
	{Name: "2026_12_10_000001_add_params_to_saved_queries_and_visualizations", Run: addParamsToSavedQueriesAndVisualizations},
	{Name: "2026_12_12_000001_add_config_and_layout_to_visualizations", Run: addConfigAndLayoutToVisualizations},
	{Name: "2026_12_16_000001_create_data_diffs_table", Run: createDataDiffsTable},
	{Name: "2026_12_20_000001_create_contracts_tables", Run: createContractsTables},
}
