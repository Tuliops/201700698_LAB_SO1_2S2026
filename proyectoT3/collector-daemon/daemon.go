package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/client"
	"github.com/redis/go-redis/v9"
)

var ctx = context.Background()

func main() {
	// nicializar el cliente de Valkey
	rdb := redis.NewClient(&redis.Options{
		Addr:     "localhost:6379",
		Password: "",
		DB:       0,
	})

	if _, err := rdb.Ping(ctx).Result(); err != nil {
		log.Fatalf("[Error] al conectar con Valkey: %v", err)
	}
	fmt.Println("[OK] Conexión establecida con Valkey.")

	// Inicializar el cliente de Docker
	dockerClient, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		log.Fatalf("[Error] al inicializar el cliente de Docker: %v", err)
	}
	fmt.Println("[OK] Conectado al demonio de Docker.")

	// Configurar el bucle de monitoreo (Polling cada 5 segundos)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	fmt.Println("\n[INFO] Daemon recolector de métricas y rendimiento iniciado. Presiona Ctrl+C para salir.")

	for {
		select {
		case <-ticker.C:
			err := collectAndStoreMetrics(dockerClient, rdb)
			if err != nil {
				fmt.Printf("[ERROR] Fallo en la recolección de métricas: %v\n", err)
			}
		}
	}
}

// Función encargada de consultar Docker, calcular rendimiento y persistir en Valkey
func collectAndStoreMetrics(docClient *client.Client, rdb *redis.Client) error {
	containers, err := docClient.ContainerList(ctx, types.ContainerListOptions{All: false})
	if err != nil {
		return err
	}

	timestamp := time.Now().Format(time.RFC3339)
	fmt.Printf("\n[%s] Procesando %d contenedor(es)...\n", timestamp, len(containers))

	for _, c := range containers {
		containerID := c.ID[:12]
		containerName := "desconocido"
		if len(c.Names) > 0 {
			containerName = c.Names[0]
		}

		// Obtener estadísticas de rendimiento (CPU y Memoria) en formato "one-shot" (stream=false)
		statsResp, err := docClient.ContainerStats(ctx, c.ID, false)
		var cpuPercent float64 = 0.0
		var memUsage uint64 = 0
		var memLimit uint64 = 0

		if err == nil {
			defer statsResp.Body.Close()
			var statsResult types.StatsJSON
			if decErr := json.NewDecoder(statsResp.Body).Decode(&statsResult); decErr == nil {
				// Cálculo de Memoria
				memUsage = statsResult.MemoryStats.Usage
				memLimit = statsResult.MemoryStats.Limit

				// Cálculo de Porcentaje de CPU
				cpuDelta := float64(statsResult.CPUStats.CPUUsage.TotalUsage - statsResult.PreCPUStats.CPUUsage.TotalUsage)
				systemDelta := float64(statsResult.CPUStats.SystemUsage - statsResult.PreCPUStats.SystemUsage)
				onlineCPUs := float64(statsResult.CPUStats.OnlineCPUs)
				if onlineCPUs == 0.0 {
					onlineCPUs = float64(len(statsResult.CPUStats.CPUUsage.PercpuUsage))
					if onlineCPUs == 0.0 {
						onlineCPUs = 1.0
					}
				}
				if systemDelta > 0.0 && cpuDelta > 0.0 {
					cpuPercent = (cpuDelta / systemDelta) * onlineCPUs * 100.0
				}
			}
		}

		metricKey := fmt.Sprintf("container:%s", containerID)

		// Persistir métricas ampliadas en un Hash de Valkey
		err = rdb.HSet(ctx, metricKey, map[string]interface{}{
			"id":          containerID,
			"name":        containerName,
			"image":       c.Image,
			"state":       c.State,
			"status":      c.Status,
			"cpu_percent": fmt.Sprintf("%.2f", cpuPercent),
			"mem_usage":   memUsage,
			"mem_limit":   memLimit,
			"timestamp":   timestamp,
		}).Err()

		if err != nil {
			fmt.Printf("  [X] Error guardando contenedor %s: %v\n", containerID, err)
		} else {
			fmt.Printf("  [✔] Contenedor [%s] -> CPU: %.2f%% | RAM: %d MB | Sincronizado.\n", containerName, cpuPercent, memUsage/(1024*1024))
		}
	}

	return nil
}
