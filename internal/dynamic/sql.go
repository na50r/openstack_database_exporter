package dynamic

import (
	"database/sql"
	"fmt"
	"net/url"
	"strings"

	_ "github.com/go-sql-driver/mysql"
)

type CinderQuota struct {
	ProjectID string
	Resource  string
	HardLimit int64
}

type NeutronQuota struct {
	ProjectID string
	Resource  string
	Limit     int32
}

func connectToDB(connectionString string) (*sql.DB, error) {
	u, err := url.Parse(connectionString)
	if err != nil {
		return nil, fmt.Errorf("failed to parse connection string for dynamic queries")
	}

	password, _ := u.User.Password()

	dsn := fmt.Sprintf(
		"%s:%s@tcp(%s)/%s",
		u.User.Username(),
		password,
		u.Host,
		strings.TrimPrefix(u.Path, "/"),
	)

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open database connection: %w", err)
	}

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	return db, nil
}

func GetCinderQuotas(connectionString string, projectIDs []string) ([]CinderQuota, error) {
	if len(projectIDs) == 0 {
		return nil, fmt.Errorf("projectIDs cannot be empty")
	}

	db, err := connectToDB(connectionString)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	placeholders := make([]string, len(projectIDs))
	args := make([]interface{}, len(projectIDs))
	for i, id := range projectIDs {
		placeholders[i] = "?"
		args[i] = id
	}

	query := fmt.Sprintf(`
		SELECT q.project_id, q.resource, q.hard_limit
		FROM quotas q
		WHERE q.deleted = 0
		AND q.project_id IN (%s)
		AND (q.resource IN ('gigabytes', 'backup_gigabytes') OR q.resource LIKE 'gigabytes\\_%%')`,
		strings.Join(placeholders, ", "),
	)

	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to execute query: %w", err)
	}
	defer rows.Close()

	var quotas []CinderQuota
	for rows.Next() {
		var q CinderQuota
		if err := rows.Scan(&q.ProjectID, &q.Resource, &q.HardLimit); err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}
		quotas = append(quotas, q)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating rows: %w", err)
	}
	return quotas, nil
}

func GetNeutronQuotas(connectionString string, projectIDs []string) ([]NeutronQuota, error) {
	if len(projectIDs) == 0 {
		return nil, fmt.Errorf("projectIDs cannot be empty")
	}

	db, err := connectToDB(connectionString)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	placeholders := make([]string, len(projectIDs))
	args := make([]interface{}, len(projectIDs))
	for i, id := range projectIDs {
		placeholders[i] = "?"
		args[i] = id
	}

	query := fmt.Sprintf(`
		SELECT q.project_id, q.resource, q.limit
		FROM quotas q
		WHERE q.project_id IS NOT NULL 
		AND q.project_id IN (%s)`,
		strings.Join(placeholders, ", "),
	)

	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to execute query: %w", err)
	}
	defer rows.Close()

	var quotas []NeutronQuota
	for rows.Next() {
		var q NeutronQuota
		if err := rows.Scan(&q.ProjectID, &q.Resource, &q.Limit); err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}
		quotas = append(quotas, q)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating rows: %w", err)
	}
	return quotas, nil
}