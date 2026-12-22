package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_sessions_table", Run: createSessionsTable},
	{Name: "0001_01_01_000002_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000003_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_22_000001_create_socket_apps_table", Run: createSocketAppsTable},
	{Name: "2026_12_22_000002_create_audit_logs_table", Run: createAuditLogsTable},
	{Name: "2026_12_22_000003_add_webhook_config_to_socket_apps", Run: addWebhookConfigToSocketApps},
	{Name: "2026_12_22_000004_create_webhook_deliveries_table", Run: createWebhookDeliveriesTable},
	{Name: "2026_12_22_000005_add_role_to_users", Run: addRoleToUsers},
	{Name: "2026_12_22_000006_create_metric_samples_table", Run: createMetricSamplesTable},
	{Name: "2026_12_22_000007_create_alert_tables", Run: createAlertTables},
}
