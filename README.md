# Dbench

Dbench 是用 Go 開發的資料庫壓力測試工具。你可以用自己的 SQL 或內建測試，查看資料庫在多個連線同時操作時的吞吐量、回應時間和錯誤次數。

## 快速建置與測試

安裝 Go 1.25.7 以上版本，下載專案並建置執行檔。

```sh
git clone https://github.com/kanpachi888/Dbench.git
cd Dbench
go build -o bin/dbench ./cmd/dbench
```

以下以 PostgreSQL 為例。換成你的測試資料庫連線資訊，再執行一次 `SELECT 1` 確認連線。

```sh
export DBENCH_HOST=127.0.0.1
export DBENCH_PORT=5432
export DBENCH_USER=bench
export DBENCH_PASSWORD='你的密碼'
export DBENCH_DATABASE=bench

./bin/dbench run -db pg -script examples/read.sql -n 1
```

## 如何使用

### 執行自己的 SQL

下例同時執行最多 8 筆查詢，持續 10 秒，每秒顯示一次進度。把 `examples/read.sql` 換成你的 SQL 檔案路徑即可。

```sh
./bin/dbench run -db pg -script examples/read.sql -workers 8 -duration 10s -interval 1s
```

### 執行內建測試

**請使用專用測試資料庫。** 每種測試第一次執行前，用 `prepare` 建表並寫入資料。之後只需重跑 `run`。

```sh
# 訂單交易，模擬下單、付款、查單、配送和庫存查詢
./bin/dbench prepare -db pg -workload tpcc
./bin/dbench run -db pg -workload tpcc -workers 8 -duration 10s

# 分析查詢，依序執行 22 題
./bin/dbench prepare -db pg -workload tpch
./bin/dbench run -db pg -workload tpch -n 22
```

內建測試改編自 TPC-C 和 TPC-H，結果不能與 TPC 官方成績直接比較。

### 查看結果

報表的 `TOTAL` 列會顯示每秒成功次數（`ok/s`）、每次成功操作的平均耗時（`avg_ms`，毫秒）和失敗次數（`errors`）。

更多用法可參考 [SQL、YAML 和 JSON 範例](examples/)，或執行 `./bin/dbench run -h`。
