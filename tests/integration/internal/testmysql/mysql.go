//go:build integration

package testmysql

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

type Database struct {
	DB  *gorm.DB
	DSN string
}

func Start(t *testing.T) *Database {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel)
	configureDockerSocketOverride()

	const (
		database = "integration"
		password = "integration-password"
	)
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "mysql:8.0",
			ExposedPorts: []string{"3306/tcp"},
			Env: map[string]string{
				"MYSQL_ROOT_PASSWORD": password,
				"MYSQL_DATABASE":      database,
			},
			Cmd: []string{
				"--default-authentication-plugin=mysql_native_password",
				"--innodb_use_native_aio=0",
			},
			WaitingFor: wait.ForLog("ready for connections").
				WithOccurrence(2).
				WithStartupTimeout(2 * time.Minute),
		},
		Started: true,
	})
	if err != nil {
		t.Fatalf("启动隔离 MySQL 容器失败: %v", err)
	}
	t.Cleanup(func() {
		terminateCtx, terminateCancel := context.WithTimeout(context.Background(), time.Minute)
		defer terminateCancel()
		if terminateErr := container.Terminate(terminateCtx); terminateErr != nil {
			t.Errorf("清理隔离 MySQL 容器失败: %v", terminateErr)
		}
	})

	host, err := container.Host(ctx)
	if err != nil {
		t.Fatalf("读取隔离 MySQL 地址失败: %v", err)
	}
	port, err := container.MappedPort(ctx, "3306/tcp")
	if err != nil {
		t.Fatalf("读取隔离 MySQL 端口失败: %v", err)
	}

	dsn := fmt.Sprintf(
		"root:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		password,
		host,
		port.Port(),
		database,
	)
	waitForDatabase(t, ctx, dsn)
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("连接隔离 MySQL 失败: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("获取隔离 MySQL 连接失败: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := sqlDB.Close(); closeErr != nil {
			t.Errorf("关闭隔离 MySQL 连接失败: %v", closeErr)
		}
	})

	return &Database{DB: db, DSN: dsn}
}

func waitForDatabase(t *testing.T, ctx context.Context, dsn string) {
	t.Helper()
	deadline := time.NewTimer(time.Minute)
	defer deadline.Stop()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	var lastErr error
	for {
		select {
		case <-ctx.Done():
			t.Fatalf("等待隔离 MySQL 就绪超时: %v", ctx.Err())
		case <-deadline.C:
			t.Fatalf("等待隔离 MySQL 就绪超时: %v", lastErr)
		case <-ticker.C:
			db, err := sql.Open("mysql", dsn)
			if err == nil {
				err = db.PingContext(ctx)
			}
			if db != nil {
				_ = db.Close()
			}
			if err == nil {
				return
			}
			lastErr = err
		}
	}
}

func configureDockerSocketOverride() {
	if os.Getenv("TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE") != "" {
		return
	}
	host := strings.TrimSpace(os.Getenv("DOCKER_HOST"))
	if strings.HasPrefix(host, "unix://") && host != "unix:///var/run/docker.sock" {
		_ = os.Setenv("TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE", "/var/run/docker.sock")
	}
}
