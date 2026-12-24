package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"dbench/internal/database"
)

type connectionOptions struct {
	fields          database.Connection
	dsnEnv          string
	flagSet, envSet bool
}

func (c *connectionOptions) register(fs *flag.FlagSet) {
	// Keep values out of flag defaults: the usage printer includes defaults
	// even when it is invoked automatically after a parsing error.
	field := func(name, help string, dst *string) {
		env := "DBENCH_" + strings.ToUpper(name)
		if value, ok := os.LookupEnv(env); ok {
			*dst = value
			c.envSet = true
		}
		fs.Func(name, help+" ("+env+")", func(value string) error {
			*dst = value
			c.flagSet = true
			return nil
		})
	}
	field("host", "hostname or IP, default 127.0.0.1", &c.fields.Host)
	field("port", "TCP port, defaults to the selected engine's port", &c.fields.Port)
	field("user", "database username", &c.fields.User)
	field("password", "database password, prefer the environment variable", &c.fields.Password)
	field("database", "database name or Oracle service name", &c.fields.Database)
	fs.StringVar(&c.dsnEnv, "dsn-env", "", "use a native DSN from this environment variable instead of individual fields")
}

func (c connectionOptions) dsn(d database.Dialect) (string, error) {
	if c.dsnEnv != "" {
		if c.flagSet {
			return "", errors.New("choose either -dsn-env or individual connection flags")
		}
		dsn := os.Getenv(c.dsnEnv)
		if strings.TrimSpace(dsn) == "" {
			return "", fmt.Errorf("set %s to a connection string", c.dsnEnv)
		}
		return dsn, nil
	}
	// Never fill missing fields from a different connection's DSN.
	if !c.flagSet && !c.envSet {
		if dsn := os.Getenv("DBENCH_DSN"); strings.TrimSpace(dsn) != "" {
			return dsn, nil
		}
	}
	return c.fields.DSN(d)
}
