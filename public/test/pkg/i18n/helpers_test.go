package i18n_test

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"go_wp/pkg/database"
	"go_wp/public/test/support"
)

func i18nTestDSN(dbname string) string {
	return fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=disable TimeZone=Asia/Shanghai",
		support.DefaultPGHost, support.DefaultPGUser, support.DefaultPGPassword, dbname, support.DefaultPGPort)
}

func newI18nTestDBConfig(dbname string) database.Config {
	return database.Config{
		Driver:       "postgres",
		DBName:       dbname,
		Host:         support.DefaultPGHost,
		Port:         5432,
		User:         support.DefaultPGUser,
		Password:     support.DefaultPGPassword,
		MaxIdleConns: 1,
		MaxOpenConns: 2,
		ServerMode:   "test",
	}
}

func randomSuffix() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
