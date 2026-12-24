package database

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-sql-driver/mysql"
)

// Connection contains unescaped values. Database is the service name on Oracle.
type Connection struct {
	Host, Port, User, Password, Database string
}

var defaultPorts = map[Dialect]string{
	MySQL: "3306", SQLServer: "1433", Postgres: "5432", Oracle: "1521",
}

func (c Connection) DSN(d Dialect) (string, error) {
	if strings.TrimSpace(c.User) == "" || strings.TrimSpace(c.Database) == "" {
		return "", errors.New("set -user and -database (DBENCH_USER and DBENCH_DATABASE), or use DBENCH_DSN")
	}
	if c.Host == "" {
		c.Host = "127.0.0.1"
	}
	if strings.HasPrefix(c.Host, "[") && strings.HasSuffix(c.Host, "]") {
		c.Host = c.Host[1 : len(c.Host)-1]
	}
	if c.Host == "" || strings.ContainsAny(c.Host, " \t\n\r,/?#@()[]\\") ||
		(strings.Contains(c.Host, ":") && net.ParseIP(c.Host) == nil) {
		return "", errors.New("use a hostname or IP address for -host and specify -port separately")
	}
	if c.Port == "" {
		c.Port = defaultPorts[d]
	}
	port, err := strconv.ParseUint(c.Port, 10, 16)
	if err != nil || port == 0 {
		return "", errors.New("-port must be an integer from 1 to 65535")
	}
	addr := net.JoinHostPort(c.Host, strconv.FormatUint(port, 10))
	if d == MySQL {
		if strings.Contains(c.User, ":") {
			return "", errors.New("MySQL DSN cannot represent a username containing ':'")
		}
		cfg := mysql.NewConfig()
		cfg.Net, cfg.Addr, cfg.DBName = "tcp", addr, c.Database
		cfg.User, cfg.Passwd, cfg.ParseTime = c.User, c.Password, true
		return cfg.FormatDSN(), nil
	}

	u := url.URL{Host: addr, User: url.UserPassword(c.User, c.Password)}
	switch d {
	case Postgres:
		u.Scheme, u.Path = "postgres", "/"+c.Database
	case Oracle:
		u.Scheme, u.Path = "oracle", "/"+c.Database
	case SQLServer:
		u.Scheme = "sqlserver"
		u.RawQuery = url.Values{"database": {c.Database}}.Encode()
	default:
		return "", errors.New("unsupported database driver")
	}
	return u.String(), nil
}
