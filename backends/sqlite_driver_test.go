package backends

// SQLite 驱动注册（测试用）。
//
// go-sqlite3-storage 默认打开驱动名 "sqlite3"。mattn/go-sqlite3（需 CGO）注册该名；
// 纯 Go 构建下没有它，构造阶段会直接报错。这里显式把 modernc 的驱动注册成
// "sqlite3"，保证后端套件在任何构建形态下都能跑语义测试。
//
// 与根模块 go-storage-lock-test/sqlite_driver_test.go 同源；两个模块各自独立编译，
// 驱动注册不能跨模块共享，因此这里复制一份。
import (
	"database/sql"

	"modernc.org/sqlite"
)

func init() {
	for _, name := range sql.Drivers() {
		if name == "sqlite3" {
			return
		}
	}
	sql.Register("sqlite3", &sqlite.Driver{})
}
