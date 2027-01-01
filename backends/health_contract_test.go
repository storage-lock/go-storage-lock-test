package backends_test

// 这份契约测试的成本很低（只是类型断言 + 空存储的接口方法集检查），
// 但它保护的是运维侧的真问题：/health 端点靠 `storage.HealthCheckable` 类型断言
// 来决定回 200 还是 503。任何一个后端悄悄丢掉 Health 方法集，k8s readiness
// 就会从"健康"变成"unsupported"，而且没有任何测试会红。
//
// 这里覆盖两个层级：
//  1. 直接实现者（11 个非基类仓）各自导出 `Health(ctx) error`；
//  2. SQL 基类（go-sql-based-storage）的实现被 13 个嵌入它的仓继承，
//     所以基类必须真的实现该接口，否则继承者全部失效。
// 合计 25 个仓（基类自己也算一个）能通过 /health 的 HealthCheckable 断言。
//
// 断言对象用零值/最小构造：只关心"类型集合里有这个方法"，不关心运行期行为。

import (
	"testing"

	access_storage "github.com/storage-lock/go-access-storage"
	cassandra_storage "github.com/storage-lock/go-cassandra-storage"
	dameng_storage "github.com/storage-lock/go-dameng-storage"
	db2_storage "github.com/storage-lock/go-db2-storage"
	etcd_storage "github.com/storage-lock/go-etcd-storage"
	file_system_storage "github.com/storage-lock/go-filesystem-storage"
	firebird_storage "github.com/storage-lock/go-firebird-storage"
	leveldb_storage "github.com/storage-lock/go-leveldb-storage"
	mariadb_storage "github.com/storage-lock/go-mariadb-storage"
	memory_storage "github.com/storage-lock/go-memory-storage"
	mongodb_storage "github.com/storage-lock/go-mongodb-storage"
	mysql_storage "github.com/storage-lock/go-mysql-storage"
	oceanbase_storage "github.com/storage-lock/go-oceanbase-storage"
	oracle_storage "github.com/storage-lock/go-oracle-storage"
	percona_storage "github.com/storage-lock/go-percona-storage"
	postgresql_storage "github.com/storage-lock/go-postgresql-storage"
	redis_storage "github.com/storage-lock/go-redis-storage"
	snowflake_storage "github.com/storage-lock/go-snowflake-storage"
	sql_based_storage "github.com/storage-lock/go-sql-based-storage"
	sqlite3_storage "github.com/storage-lock/go-sqlite3-storage"
	sqlserver_storage "github.com/storage-lock/go-sqlserver-storage"
	sybase_storage "github.com/storage-lock/go-sybase-storage"
	teradata_storage "github.com/storage-lock/go-teradata-storage"
	tidb_storage "github.com/storage-lock/go-tidb-storage"
	zookeeper_storage "github.com/storage-lock/go-zookeeper-storage"

	"github.com/storage-lock/go-storage"
)

// healthy 断言某个后端类型的方法集里包含 Health(ctx) error。
//
// 传零值指针即可：接口断言看的是动态类型的方法集，不需要真实连上存储。
// 不能用泛型参数化——Go 不支持把 *T（类型参数的指针）再断言成接口。
func healthy(t *testing.T, name string, value any) {
	t.Helper()
	if _, ok := value.(storage.HealthCheckable); !ok {
		t.Fatalf("%s: 期望实现 storage.HealthCheckable，实际没有（/health 对该后端会回 unsupported）", name)
	}
	if _, ok := value.(storage.Storage); !ok {
		t.Fatalf("%s: 也没有实现 storage.Storage", name)
	}
}

// TestDirectImplementations 覆盖 12 个直接在各自仓里定义 Health 的后端。
func TestDirectImplementations(t *testing.T) {
	healthy(t, "go-cassandra-storage", &cassandra_storage.CassandraStorage{})
	healthy(t, "go-etcd-storage", &etcd_storage.EtcdStorage{})
	healthy(t, "go-filesystem-storage", &file_system_storage.FileSystemStorage{})
	healthy(t, "go-leveldb-storage", &leveldb_storage.LevelDBStorage{})
	healthy(t, "go-mariadb-storage", &mariadb_storage.MariadbStorage{})
	healthy(t, "go-memory-storage", &memory_storage.MemoryStorage{})
	healthy(t, "go-mongodb-storage", &mongodb_storage.MongoStorage{})
	healthy(t, "go-redis-storage", &redis_storage.RedisStorage{})
	healthy(t, "go-sqlite3-storage", &sqlite3_storage.Sqlite3Storage{})
	healthy(t, "go-tidb-storage", &tidb_storage.TidbStorage{})
	healthy(t, "go-zookeeper-storage", &zookeeper_storage.ZookeeperStorage{})
}

// TestSQLBaseClassContract 覆盖 SQL 基类本身，以及所有嵌入它的后端。
// 基类丢掉 Health 会让下面每一个仓同时失去 /health 支持。
func TestSQLBaseClassContract(t *testing.T) {
	healthy(t, "go-sql-based-storage（基类）", &sql_based_storage.SqlBasedStorage{})
	healthy(t, "go-access-storage", &access_storage.AccessStorage{})
	healthy(t, "go-dameng-storage", &dameng_storage.DaMengStorage{})
	healthy(t, "go-db2-storage", &db2_storage.DB2Storage{})
	healthy(t, "go-firebird-storage", &firebird_storage.FirebirdStorage{})
	healthy(t, "go-mysql-storage", &mysql_storage.MysqlStorage{})
	healthy(t, "go-oceanbase-storage", &oceanbase_storage.OceanBaseStorage{})
	healthy(t, "go-oracle-storage", &oracle_storage.OracleStorage{})
	healthy(t, "go-percona-storage", &percona_storage.PerconaStorage{})
	healthy(t, "go-postgresql-storage", &postgresql_storage.PostgresqlStorage{})
	healthy(t, "go-snowflake-storage", &snowflake_storage.SnowflakeStorage{})
	healthy(t, "go-sqlserver-storage", &sqlserver_storage.SqlServerStorage{})
	healthy(t, "go-sybase-storage", &sybase_storage.SybaseStorage{})
	healthy(t, "go-teradata-storage", &teradata_storage.TeradataStorage{})
}
