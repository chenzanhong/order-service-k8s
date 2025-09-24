package main

import (
	"fmt"
	"os"

	"github.com/bwmarrin/snowflake"
)

var node *snowflake.Node

func initSnowflake() {
	podName := os.Getenv("POD_NAME")
	if podName == "" {
		podName, _ = os.Hostname()
	}

	// 简单哈希生成 Node ID (0-1023)
	var nodeID int64
	for i := 0; i < len(podName); i++ {
		nodeID = (nodeID*31 + int64(podName[i])) % 1024
	}

	var err error
	node, err = snowflake.NewNode(nodeID)
	if err != nil {
		panic(err)
	}
	fmt.Printf("✅ Snowflake Node ID: %d\n", nodeID)
}

func generateID() int64 {
	return node.Generate().Int64()
}
