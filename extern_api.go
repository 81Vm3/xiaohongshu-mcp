package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
)

// APIResponse 统一API响应格式
type APIResponse struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Error   string      `json:"error,omitempty"`
}

// ToolCallRequest 工具调用请求
type ToolCallRequest struct {
	Tool   string                 `json:"tool"`
	Params map[string]interface{} `json:"params,omitempty"`
}

// createCORSMiddleware 创建CORS中间件
func createCORSMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With, X-API-Key")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}

		c.Next()
	}
}

// createAuthMiddleware 创建身份验证中间件
func createAuthMiddleware(authKey string) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 从多个可能的header中获取认证密钥
		key := c.GetHeader("Authorization")
		if key == "" {
			key = c.GetHeader("X-API-Key")
		}
		if key == "" {
			key = c.GetHeader("X-Auth-Key")
		}

		// 支持 Bearer token 格式
		if strings.HasPrefix(key, "Bearer ") {
			key = strings.TrimPrefix(key, "Bearer ")
		}

		// 验证密钥
		if key != authKey {
			c.JSON(401, APIResponse{
				Success: false,
				Error:   "未授权访问，请提供有效的认证密钥",
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

// setupAPIRoutes 设置API路由
func setupAPIRoutes(appServer *AppServer, authKey string) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(createCORSMiddleware())
	router.Use(gin.Logger(), gin.Recovery())

	// 健康检查（无需认证）
	router.GET("/health", func(c *gin.Context) {
		c.JSON(200, APIResponse{
			Success: true,
			Data:    map[string]string{"status": "ok", "service": "xiaohongshu-api"},
		})
	})

	// 创建身份验证中间件
	authMiddleware := createAuthMiddleware(authKey)

	// API v1 路由组（需要认证）
	v1 := router.Group("/api/v1")
	v1.Use(authMiddleware)
	{
		// 通用工具调用端点
		v1.POST("/tools/:tool", handleToolCall(appServer))

		// 便捷端点
		v1.POST("/check-login-status", handleCheckLoginStatusAPI(appServer))
		v1.POST("/get-login-qrcode", handleGetLoginQrcodeAPI(appServer))
		v1.POST("/publish-content", handlePublishContentAPI(appServer))
		v1.POST("/publish-video", handlePublishVideoAPI(appServer))
		v1.POST("/list-feeds", handleListFeedsAPI(appServer))
		v1.POST("/search-feeds", handleSearchFeedsAPI(appServer))
		v1.POST("/get-feed-detail", handleGetFeedDetailAPI(appServer))
		v1.POST("/user-profile", handleUserProfileAPI(appServer))
		v1.POST("/like-feed", handleLikeFeedAPI(appServer))
		v1.POST("/favorite-feed", handleFavoriteFeedAPI(appServer))
		v1.POST("/post-comment", handlePostCommentAPI(appServer))
	}

	return router
}

// handleToolCall 通用工具调用处理器
func handleToolCall(appServer *AppServer) gin.HandlerFunc {
	return func(c *gin.Context) {
		toolName := c.Param("tool")

		var req ToolCallRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(400, APIResponse{
				Success: false,
				Error:   fmt.Sprintf("无效的请求格式: %v", err),
			})
			return
		}

		req.Tool = toolName
		result := executeToolCall(appServer, req)

		if result.IsError {
			c.JSON(500, APIResponse{
				Success: false,
				Error:   getErrorMessage(result),
			})
		} else {
			c.JSON(200, APIResponse{
				Success: true,
				Data:    getResultData(result),
			})
		}
	}
}

// executeToolCall 执行工具调用
func executeToolCall(appServer *AppServer, req ToolCallRequest) *MCPToolResult {
	ctx := context.Background()

	switch req.Tool {
	case "check-login-status":
		return appServer.handleCheckLoginStatus(ctx)
	case "get-login-qrcode":
		return appServer.handleGetLoginQrcode(ctx)
	case "publish-content":
		return appServer.handlePublishContent(ctx, req.Params)
	case "publish-video":
		return appServer.handlePublishVideo(ctx, req.Params)
	case "list-feeds":
		return appServer.handleListFeeds(ctx)
	case "search-feeds":
		// 转换参数格式
		keyword, _ := req.Params["keyword"].(string)
		filters := FilterOption{}
		if filtersData, ok := req.Params["filters"].(map[string]interface{}); ok {
			if sortBy, ok := filtersData["sort_by"].(string); ok {
				filters.SortBy = sortBy
			}
			if noteType, ok := filtersData["note_type"].(string); ok {
				filters.NoteType = noteType
			}
			if publishTime, ok := filtersData["publish_time"].(string); ok {
				filters.PublishTime = publishTime
			}
			if searchScope, ok := filtersData["search_scope"].(string); ok {
				filters.SearchScope = searchScope
			}
			if location, ok := filtersData["location"].(string); ok {
				filters.Location = location
			}
		}
		return appServer.handleSearchFeeds(ctx, SearchFeedsArgs{Keyword: keyword, Filters: filters})
	case "get-feed-detail":
		return appServer.handleGetFeedDetail(ctx, req.Params)
	case "user-profile":
		return appServer.handleUserProfile(ctx, req.Params)
	case "like-feed":
		return appServer.handleLikeFeed(ctx, req.Params)
	case "favorite-feed":
		return appServer.handleFavoriteFeed(ctx, req.Params)
	case "post-comment":
		return appServer.handlePostComment(ctx, req.Params)
	default:
		return &MCPToolResult{
			Content: []MCPContent{{
				Type: "text",
				Text: fmt.Sprintf("未知的工具: %s", req.Tool),
			}},
			IsError: true,
		}
	}
}

// getErrorMessage 提取错误消息
func getErrorMessage(result *MCPToolResult) string {
	if len(result.Content) > 0 {
		return result.Content[0].Text
	}
	return "未知错误"
}

// getResultData 提取结果数据
func getResultData(result *MCPToolResult) interface{} {
	if len(result.Content) > 0 {
		content := result.Content[0]
		if content.Type == "text" {
			// 尝试解析JSON
			var data interface{}
			if err := json.Unmarshal([]byte(content.Text), &data); err == nil {
				return data
			}
			return content.Text
		} else if content.Type == "image" {
			return map[string]interface{}{
				"type":     "image",
				"mimeType": content.MimeType,
				"data":     content.Data,
			}
		}
	}
	return nil
}

// 便捷端点处理器
func handleCheckLoginStatusAPI(appServer *AppServer) gin.HandlerFunc {
	return func(c *gin.Context) {
		result := appServer.handleCheckLoginStatus(context.Background())
		sendAPIResponse(c, result)
	}
}

func handleGetLoginQrcodeAPI(appServer *AppServer) gin.HandlerFunc {
	return func(c *gin.Context) {
		result := appServer.handleGetLoginQrcode(context.Background())
		sendAPIResponse(c, result)
	}
}

func handlePublishContentAPI(appServer *AppServer) gin.HandlerFunc {
	return func(c *gin.Context) {
		var params map[string]interface{}
		c.ShouldBindJSON(&params)
		result := appServer.handlePublishContent(context.Background(), params)
		sendAPIResponse(c, result)
	}
}

func handlePublishVideoAPI(appServer *AppServer) gin.HandlerFunc {
	return func(c *gin.Context) {
		var params map[string]interface{}
		c.ShouldBindJSON(&params)
		result := appServer.handlePublishVideo(context.Background(), params)
		sendAPIResponse(c, result)
	}
}

func handleListFeedsAPI(appServer *AppServer) gin.HandlerFunc {
	return func(c *gin.Context) {
		result := appServer.handleListFeeds(context.Background())
		sendAPIResponse(c, result)
	}
}

func handleSearchFeedsAPI(appServer *AppServer) gin.HandlerFunc {
	return func(c *gin.Context) {
		var params map[string]interface{}
		c.ShouldBindJSON(&params)

		keyword, _ := params["keyword"].(string)
		filters := FilterOption{}
		if filtersData, ok := params["filters"].(map[string]interface{}); ok {
			if sortBy, ok := filtersData["sort_by"].(string); ok {
				filters.SortBy = sortBy
			}
			if noteType, ok := filtersData["note_type"].(string); ok {
				filters.NoteType = noteType
			}
			if publishTime, ok := filtersData["publish_time"].(string); ok {
				filters.PublishTime = publishTime
			}
			if searchScope, ok := filtersData["search_scope"].(string); ok {
				filters.SearchScope = searchScope
			}
			if location, ok := filtersData["location"].(string); ok {
				filters.Location = location
			}
		}

		result := appServer.handleSearchFeeds(context.Background(), SearchFeedsArgs{Keyword: keyword, Filters: filters})
		sendAPIResponse(c, result)
	}
}

func handleGetFeedDetailAPI(appServer *AppServer) gin.HandlerFunc {
	return func(c *gin.Context) {
		var params map[string]interface{}
		c.ShouldBindJSON(&params)
		result := appServer.handleGetFeedDetail(context.Background(), params)
		sendAPIResponse(c, result)
	}
}

func handleUserProfileAPI(appServer *AppServer) gin.HandlerFunc {
	return func(c *gin.Context) {
		var params map[string]interface{}
		c.ShouldBindJSON(&params)
		result := appServer.handleUserProfile(context.Background(), params)
		sendAPIResponse(c, result)
	}
}

func handleLikeFeedAPI(appServer *AppServer) gin.HandlerFunc {
	return func(c *gin.Context) {
		var params map[string]interface{}
		c.ShouldBindJSON(&params)
		result := appServer.handleLikeFeed(context.Background(), params)
		sendAPIResponse(c, result)
	}
}

func handleFavoriteFeedAPI(appServer *AppServer) gin.HandlerFunc {
	return func(c *gin.Context) {
		var params map[string]interface{}
		c.ShouldBindJSON(&params)
		result := appServer.handleFavoriteFeed(context.Background(), params)
		sendAPIResponse(c, result)
	}
}

func handlePostCommentAPI(appServer *AppServer) gin.HandlerFunc {
	return func(c *gin.Context) {
		var params map[string]interface{}
		c.ShouldBindJSON(&params)
		result := appServer.handlePostComment(context.Background(), params)
		sendAPIResponse(c, result)
	}
}

// sendAPIResponse 发送API响应
func sendAPIResponse(c *gin.Context, result *MCPToolResult) {
	if result.IsError {
		c.JSON(500, APIResponse{
			Success: false,
			Error:   getErrorMessage(result),
		})
	} else {
		c.JSON(200, APIResponse{
			Success: true,
			Data:    getResultData(result),
		})
	}
}

// StartExternAPIServer 启动外部API服务器
func StartExternAPIServer(appServer *AppServer, port, authKey string) error {
	router := setupAPIRoutes(appServer, authKey)

	server := &http.Server{
		Addr:         port,
		Handler:      router,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 60 * time.Second,
	}

	logrus.Infof("启动外部API服务器: %s", port)
	logrus.Infof("API认证已启用，请在请求头中提供认证密钥")

	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("外部API服务器启动失败: %v", err)
	}

	return nil
}
