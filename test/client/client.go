package main

import (
	"context"
	"log"
	"time"

	"music-rec-system/pb" // 确保路径一致

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	// 1. 建立连接（使用不安全的凭证，因为是本地测试）
	conn, err := grpc.Dial("localhost:50051", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("无法连接服务端: %v", err)
	}
	defer conn.Close()

	// 2. 创建客户端对象
	c := pb.NewMusicRecommenderClient(conn)

	// 3. 设置超时上下文（防止请求卡死）
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	// 4. 发起请求：告诉服务端，用户 ID 是 888，现在心情很 Happy
	log.Println("正在请求推荐歌曲...")
	r, err := c.GetRecommendations(ctx, &pb.RecommendRequest{
		UserId: "888",
		Mood:   "Happy",
	})
	if err != nil {
		log.Fatalf("调用失败: %v", err)
	}

	// 5. 打印服务端返回的推荐结果
	log.Println("--- 推荐列表 ---")
	for _, song := range r.GetSongs() {
		log.Printf("🎵 歌名: %-10s | 🎤 歌手: %s", song.Title, song.Artist)
	}
}
