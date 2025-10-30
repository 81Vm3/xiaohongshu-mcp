package main

import (
	"flag"
	"os"

	"github.com/sirupsen/logrus"
	"github.com/xpzouying/xiaohongshu-mcp/configs"
)

func main() {
	var (
		headless bool
		binPath  string // 浏览器二进制文件路径
		port     string
		apiPort  string // 外部API服务器端口
		authKey  string // API认证密钥
	)
	flag.BoolVar(&headless, "headless", true, "是否无头模式")
	flag.StringVar(&binPath, "bin", "", "浏览器二进制文件路径")
	flag.StringVar(&port, "port", ":18060", "MCP服务器端口")
	flag.StringVar(&apiPort, "api-port", ":18061", "外部API服务器端口")
	flag.StringVar(&authKey, "auth-key", "xiaohongshu-api-key-2024", "外部API认证密钥")
	flag.Parse()

	if len(binPath) == 0 {
		binPath = os.Getenv("ROD_BROWSER_BIN")
	}

	configs.InitHeadless(headless)
	configs.SetBinPath(binPath)

	// 初始化服务
	xiaohongshuService := NewXiaohongshuService()

	// 创建并启动应用服务器
	appServer := NewAppServer(xiaohongshuService)

	// 启动外部API服务器
	go func() {
		logrus.Infof("启动外部API服务器在端口 %s", apiPort)
		if authKey == "" {
			logrus.Fatalf("API认证密钥不能为空")
		}
		if err := StartExternAPIServer(appServer, apiPort, authKey); err != nil {
			logrus.Fatalf("failed to start external API server: %v", err)
		}
	}()

	// 启动MCP服务器
	if err := appServer.Start(port); err != nil {
		logrus.Fatalf("failed to run server: %v", err)
	}
}
