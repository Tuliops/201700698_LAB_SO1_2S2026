package main

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

var ctx = context.Background()

func main() {
	// Inicializar cleinte de Valkey/Redis

	//localhost: 6379

	//// Dentro de Kubernetes usarías "valkeyinstance-sample-valkey.default.svc.cluster.local:6379"

	rdb := redis.NewClient(&redis.Options{
		Addr:     "localhost:6379",
		Password: "",
		DB:       0, //Base de Datos
	})

	// Verificar la conectividad con el servidor

	pong, err := rdb.Ping(ctx).Result()

	if err != nil {
		fmt.Println("[ERROR] Conexion con Valkey: %v\n", err)
		return

	}

	fmt.Printf("[OK] Conexion exitosa con valkey:%s\n", pong)

	// Simulacion de metricas purebas

	containerID := "a1b2c3d4e5f6"
	metricKey := fmt.Sprintf("container:%s", containerID)

	err = rdb.HSet(ctx, metricKey, map[string]interface{}{
		"name":         "daemon_monitor_v1",
		"status":       "running",
		"cpu_usage":    "14.2%",
		"memory_usage": "64.8MB",
		"timestamp":    time.Now().Format(time.RFC3339),
	}).Err()

	if err != nil {
		fmt.Printf("[Error]  Guardar merica: %v\n", err)
		return
	}
	fmt.Printf("\n[OK] Metrica del contenedor [%s] almacenada en memoria exitosamente.\n", containerID)

	//Consutar y Recuperar estado actual del contenedor

	conteinerData, err := rdb.HGetAll(ctx, metricKey).Result()

	if err != nil {
		fmt.Printf("[ERROR] Consulta a Metricas : %v\n ", err)
		return

	}

	fmt.Println("\n --> ESTADO ACTUAL RECUPERADO DESDE VALKEY ")

	for field, value := range conteinerData {
		fmt.Printf("  %s: %s\n", field, value)
	}
}
