package store

import "time"

// DefaultTimeout 是单个数据库操作的默认超时时间（可被查询超时环境变量覆盖）。
const DefaultTimeout = 60 * time.Second
