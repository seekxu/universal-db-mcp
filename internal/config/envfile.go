package config

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// LoadEnvFile 读取 .env 文件并写入当前进程环境变量。
// 规则：
//   - 每行 KEY=VALUE，忽略空行与以 # 开头的注释行；
//   - 值两侧成对的单引号/双引号会被去掉；
//   - 已存在的系统环境变量优先，不会被文件中的同名项覆盖；
//   - 支持 export 前缀；
//   - Unix 换行（\n）与 Windows 换行（\r\n）均可。
func LoadEnvFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("打开环境变量文件失败: %w", err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return fmt.Errorf("第 %d 行格式错误（应为 KEY=VALUE）: %s", lineNo, line)
		}
		key = strings.TrimSpace(key)
		if key == "" {
			return fmt.Errorf("第 %d 行缺少变量名", lineNo)
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 {
			if (value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'') {
				value = value[1 : len(value)-1]
			}
		}
		if _, exists := os.LookupEnv(key); exists && strings.TrimSpace(os.Getenv(key)) != "" {
			continue
		}
		if err := os.Setenv(key, value); err != nil {
			return fmt.Errorf("设置环境变量 %s 失败: %w", key, err)
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("读取环境变量文件失败: %w", err)
	}
	return nil
}
