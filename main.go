package main

import (
	"context"
	"encoding/json"
	"log"
	"net"
	"strings"

	"music-rec-system/pb"

	"github.com/sashabaranov/go-openai"
	"google.golang.org/grpc"
)

type server struct {
	pb.UnimplementedMusicRecommenderServer
}

// 定义一个结构体，用来接收 AI 返回的 JSON 数据 (相当于 Java 的 DTO)
type AISong struct {
	Title  string `json:"title"`
	Artist string `json:"artist"`
}

func (s *server) GetRecommendations(ctx context.Context, req *pb.RecommendRequest) (*pb.RecommendResponse, error) {
	log.Printf("【收到请求】 用户ID=%s, 心情=%s", req.UserId, req.Mood)

	// 1. 配置大模型客户端
	// 使用申请到的 ChatAnywhere 免费 API Key
	config := openai.DefaultConfig("sk-rMcNduMG4Y6YekZpgK17UtcyVjuSMPdZBFEYkMCdfQv4mwSH")
	// 使用国内中转加速地址，注意必须保留 /v1 结尾
	config.BaseURL = "https://api.chatanywhere.tech/v1"
	client := openai.NewClientWithConfig(config)

	// 2. 构造给 AI 的提示词 (Prompt Engineering)
	// 我们严苛地要求 AI 必须返回 JSON 数组，方便代码解析
	prompt := `你是一个懂心理学的资深音乐DJ。用户现在的心情是："` + req.Mood + `"。
请为他推荐3首最适合当下心情的中文流行歌曲。
【强制要求】你只能严格输出一个JSON数组，不要包含任何Markdown标记(如 \` + "```" + `json)、不要有前言后语。
示例格式：[{"title": "稻香", "artist": "周杰伦"}]`

	log.Println("正在呼叫大语言模型，请稍候...")

	// 3. 发送请求给大模型
	resp, err := client.CreateChatCompletion(
		ctx, // 把超时上下文传进去，如果大模型卡住了，gRPC可以及时掐断
		openai.ChatCompletionRequest{
			Model: "gpt-3.5-turbo", // 替换为转发 API 免费支持的模型
			Messages: []openai.ChatCompletionMessage{
				{
					Role:    openai.ChatMessageRoleUser,
					Content: prompt,
				},
			},
		},
	)

	// 如果调用大模型失败，我们给个保底推荐（系统不能崩溃）
	if err != nil {
		log.Printf("调用大模型失败: %v", err)
		return fallbackRecommendations(), nil
	}

	// 4. 获取 AI 返回的文本内容
	aiText := resp.Choices[0].Message.Content
	// 清理一下可能的首尾空白字符
	aiText = strings.TrimSpace(aiText)
	log.Printf("大模型原始返回: \n%s", aiText)

	// 5. 将 JSON 字符串解析(反序列化)成 Go 的切片
	var aiSongs []AISong
	err = json.Unmarshal([]byte(aiText), &aiSongs)
	if err != nil {
		log.Printf("解析 AI 的 JSON 失败: %v", err)
		return fallbackRecommendations(), nil
	}

	// 6. 转换成 Protobuf 定义的格式并返回
	var finalSongs []*pb.Song
	for _, as := range aiSongs {
		finalSongs = append(finalSongs, &pb.Song{
			Title:  as.Title,
			Artist: as.Artist,
		})
	}

	log.Println("推荐成功！数据已打包装车送往客户端。")
	return &pb.RecommendResponse{Songs: finalSongs}, nil
}

// 兜底策略：如果大模型挂了，总不能让页面开天窗
func fallbackRecommendations() *pb.RecommendResponse {
	return &pb.RecommendResponse{
		Songs: []*pb.Song{
			{Title: "网络异常-默认推荐", Artist: "系统管理员"},
		},
	}
}

func main() {
	lis, err := net.Listen("tcp", ":50051")
	if err != nil {
		log.Fatalf("监听失败: %v", err)
	}

	s := grpc.NewServer()
	pb.RegisterMusicRecommenderServer(s, &server{})

	log.Println("🔥 AI 音乐推荐微服务已启动在 :50051，等待接入...")
	if err := s.Serve(lis); err != nil {
		log.Fatalf("启动失败: %v", err)
	}
}
