package main

import (
	"context"
	"log"
	"os"
	"time"

	"transport-api/internal/api"
	"transport-api/internal/db"
	"transport-api/internal/store"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := db.New(ctx)
	if err != nil {
		log.Fatalf("数据库连接失败: %v", err)
	}
	defer pool.Close()
	log.Println("db connected")

	r := api.NewRouter(store.New(pool))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8081"
	}
	log.Printf("listening on http://localhost:%s", port)
	if err := r.Run(":" + port); err != nil {
		log.Fatal(err)
	}
}
