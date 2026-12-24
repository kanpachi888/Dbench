package database

import (
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/microsoft/go-mssqldb/msdsn"
	"github.com/sijms/go-ora/v2/configurations"
)

// Round-trip through the actual drivers, including reserved URL characters.
func TestConnectionDrivers(t *testing.T) {
	c := Connection{User: "bench@lab", Password: "a:/@ ?&%+#密碼", Database: "bench_1"}
	build := func(d Dialect) string {
		t.Helper()
		dsn, err := c.DSN(d)
		if err != nil {
			t.Fatal(err)
		}
		return dsn
	}
	my, err := mysql.ParseDSN(build(MySQL))
	if err != nil || my.Addr != "127.0.0.1:3306" || my.User != c.User || my.Passwd != c.Password || my.DBName != c.Database || !my.ParseTime {
		t.Error("MySQL settings did not round-trip")
	}
	pg, err := pgconn.ParseConfig(build(Postgres))
	if err != nil || pg.Host != "127.0.0.1" || pg.Port != 5432 || pg.User != c.User || pg.Password != c.Password || pg.Database != c.Database {
		t.Error("PostgreSQL settings did not round-trip")
	}
	ms, err := msdsn.Parse(build(SQLServer))
	if err != nil || ms.Host != "127.0.0.1" || ms.Port != 1433 || ms.User != c.User || ms.Password != c.Password || ms.Database != c.Database {
		t.Error("SQL Server settings did not round-trip")
	}
	ora, err := configurations.ParseConfig(build(Oracle))
	if err != nil || len(ora.Servers) != 1 || ora.Servers[0].Addr != "127.0.0.1" || ora.Servers[0].Port != 1521 ||
		ora.UserID != c.User || ora.Password != c.Password || ora.ServiceName != c.Database {
		t.Error("Oracle settings did not round-trip")
	}
}

func TestConnectionAddress(t *testing.T) {
	for _, host := range []string{"::1", "[::1]"} {
		c := Connection{Host: host, Port: "6000", User: "user", Database: "db"}
		for _, d := range []Dialect{Postgres, SQLServer, Oracle, MySQL} {
			dsn, err := c.DSN(d)
			if err != nil || !strings.Contains(dsn, "[::1]:6000") {
				t.Errorf("%s IPv6 override failed", d)
			}
		}
	}
	for _, c := range []Connection{
		{User: "a"}, {Database: "bench"},
		{User: "a", Database: "bench", Host: "localhost:5432"},
		{User: "a", Database: "bench", Port: "65536"},
		{User: "a", Database: "bench", Port: "0"},
		{User: "a", Database: "bench", Port: "abc"},
	} {
		if _, err := c.DSN(Postgres); err == nil {
			t.Error("invalid connection accepted")
		}
	}
}
