# Analytics Service - 金融数据分析后端服务

纯后端Go语言实现的金融数据分析服务，支持大规模时序数据的异常值检测和定投策略回测。

## 功能特性

### 1. 异常值检测 (IQR方法)
- 基于四分位数距（Interquartile Range）统计学方法
- 同时检测 `price`、`volume`、`turnover` 三个字段的异常
- 返回每个字段的Q1、Q3、IQR、上下界、异常值详情

### 2. 定投策略回测
- 支持日定投、周定投、月定投三种频率
- 计算指标：
  - 总投入金额
  - 最终资产价值
  - 总收益率
  - **夏普比率**（年化，默认无风险利率3%）
  - **最大回撤**（含起止时间点）
- 返回完整的投资记录和权益曲线

### 3. 任务持久化与历史查询
- 支持 InfluxDB 2.x 存储历史计算任务
- 提供内存模式（无InfluxDB时自动使用）
- 支持分页查询历史任务列表
- 支持按任务ID查询详情

## 项目结构

```
wc2/
├── analytics/          # 分析算法
│   ├── outlier.go      # IQR异常值检测
│   └── dca.go          # 定投策略+夏普比率+最大回撤
├── config/             # 配置加载
│   └── config.go       # 环境变量配置
├── handlers/           # HTTP处理器
│   └── handlers.go     # 路由处理逻辑
├── models/             # 数据模型
│   └── models.go       # 数据结构定义
├── storage/            # 存储层
│   ├── storage.go      # 存储接口
│   ├── influxdb.go     # InfluxDB实现
│   └── memory.go       # 内存实现(用于测试)
├── main.go             # 入口
├── go.mod
├── go.sum
└── testdata.json       # 示例测试数据
```

## 快速开始

### 编译

```bash
go build -o analytics-service.exe .
```

### 启动 (内存存储模式)

```bash
$env:STORAGE_USE_MEMORY="true"
$env:SERVER_PORT="8080"
.\analytics-service.exe
```

### 启动 (InfluxDB模式)

```bash
$env:INFLUXDB_URL="http://localhost:8086"
$env:INFLUXDB_TOKEN="your-token-here"
$env:INFLUXDB_ORG="your-org"
$env:INFLUXDB_BUCKET="analytics_tasks"
.\analytics-service.exe
```

## 环境变量

| 变量名 | 默认值 | 说明 |
|--------|--------|------|
| `SERVER_HOST` | `0.0.0.0` | 服务监听地址 |
| `SERVER_PORT` | `8080` | 服务监听端口 |
| `STORAGE_USE_MEMORY` | `false` | 是否使用内存存储 |
| `INFLUXDB_URL` | `http://localhost:8086` | InfluxDB地址 |
| `INFLUXDB_TOKEN` | - | InfluxDB Token(必填，否则回退到内存模式) |
| `INFLUXDB_ORG` | `analytics` | InfluxDB组织名 |
| `INFLUXDB_BUCKET` | `analytics_tasks` | InfluxDB Bucket名 |

## API 接口

### 1. 健康检查

```http
GET /api/v1/health
```

**响应示例：**
```json
{
  "success": true,
  "data": { "status": "ok", "time": "2026-06-21T00:00:00+08:00" }
}
```

---

### 2. 异常值检测

```http
POST /api/v1/outliers/detect
Content-Type: application/json
```

**请求体：**
```json
{
  "data": [
    { "timestamp": 1717200000, "price": 100.0, "volume": 1000.0, "turnover": 100000.0 },
    { "timestamp": 1717286400, "price": 102.5, "volume": 1100.0, "turnover": 112750.0 }
  ]
}
```

**字段说明：**
| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `timestamp` | int64 | ✅ | Unix时间戳(秒) |
| `price` | float64 | ✅ | 价格 |
| `volume` | float64 | ✅ | 成交量 |
| `turnover` | float64 | ✅ | 成交额 |

**响应示例：**
```json
{
  "success": true,
  "data": {
    "task_id": "bdde0ff89430b1ad72a2e4731018453e",
    "total_data": 30,
    "by_field": {
      "price": { "q1": 104.25, "q3": 118.75, "iqr": 14.5, "lower_fence": 82.5, "upper_fence": 140.5, "count": 1 }
    },
    "outliers": [
      { "index": 19, "timestamp": 1718841600, "field": "price", "value": 500, "lower_bound": 82.5, "upper_bound": 140.5 }
    ]
  }
}
```

---

### 3. 定投策略计算

```http
POST /api/v1/dca/compute
Content-Type: application/json
```

**请求体：**
```json
{
  "data": [
    { "timestamp": 1717200000, "price": 100.0, "volume": 1000.0, "turnover": 100000.0 }
  ],
  "config": {
    "invest_interval": "daily",
    "invest_amount_per_period": 1000,
    "risk_free_rate": 0.03,
    "annualization_factor": 252
  }
}
```

**配置项说明：**
| 字段 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `invest_interval` | string | `daily` | 定投频率: `daily`/`weekly`/`monthly` |
| `invest_amount_per_period` | float64 | `1000` | 每期投入金额 |
| `risk_free_rate` | float64 | `0.03` | 年化无风险利率 |
| `annualization_factor` | float64 | `252` | 年化因子(日频=252) |

**响应关键指标：**
```json
{
  "success": true,
  "data": {
    "task_id": "fe625c69e65f750e275dbe63b95850ef",
    "total_invested": 30000,
    "final_value": 33510.87,
    "total_return": 3510.87,
    "total_return_rate": 0.117,
    "sharpe_ratio": 5.48,
    "max_drawdown": 0.757,
    "max_drawdown_start": 1718841600,
    "max_drawdown_end": 1718928000,
    "investment_records": [
      { "invest_date": 1717200000, "invest_price": 100, "shares": 10, "cumulative_shares": 10, "cumulative_cost": 1000 }
    ],
    "equity_curve": [
      { "timestamp": 1717200000, "value": 1000, "cost": 1000, "drawdown": 0 }
    ]
  }
}
```

---

### 4. 任务列表查询

```http
GET /api/v1/tasks?type=outlier_detection&status=success&offset=0&limit=20
```

**查询参数：**
| 参数 | 类型 | 说明 |
|------|------|------|
| `type` | string | 可选，任务类型: `outlier_detection` / `dca_strategy` |
| `status` | string | 可选，任务状态: `success` / `failed` |
| `offset` | int | 可选，偏移量，默认0 |
| `limit` | int | 可选，每页条数，默认20，最大500 |

---

### 5. 任务详情查询

```http
GET /api/v1/tasks/{task_id}
```

---

## 算法说明

### IQR 异常值检测

四分位数距（Interquartile Range）是一种鲁棒的统计学异常值检测方法：

```
Q1 = 第25百分位数
Q3 = 第75百分位数
IQR = Q3 - Q1
下界 = Q1 - 1.5 * IQR
上界 = Q3 + 1.5 * IQR
超出上下界的数据点视为异常值
```

### 夏普比率 (Sharpe Ratio)

衡量投资组合每承担一单位风险所获得的超额收益：

```
Sharpe = (平均超额收益 / 标准差) * √年化因子
超额收益 = 每期收益率 - 无风险利率/年化因子
```

### 最大回撤 (Max Drawdown)

衡量从历史最高点到后续最低点的最大跌幅，反映最坏情况下的亏损：

```
当前回撤 = (历史最高价值 - 当前价值) / 历史最高价值
最大回撤 = max(当前回撤)
```

## 示例：使用 curl 测试

```bash
# 异常值检测
curl -X POST http://localhost:8080/api/v1/outliers/detect ^
  -H "Content-Type: application/json" ^
  -d "{\"data\":[{\"timestamp\":1717200000,\"price\":100,\"volume\":1000,\"turnover\":100000}]}"

# 定投策略计算
curl -X POST http://localhost:8080/api/v1/dca/compute ^
  -H "Content-Type: application/json" ^
  -d "{\"config\":{\"invest_interval\":\"daily\",\"invest_amount_per_period\":1000},\"data\":[{\"timestamp\":1717200000,\"price\":100,\"volume\":1000,\"turnover\":100000}]}"

# 查询任务列表
curl http://localhost:8080/api/v1/tasks?limit=10
```
