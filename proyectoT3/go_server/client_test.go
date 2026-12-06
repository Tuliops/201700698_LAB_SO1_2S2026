package main

import (
	"context"
	"testing"
	"time"

	pb "go_server/proto"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func TestSendReport(t *testing.T) {
	// Conexión al servidor gRPC local
	conn, err := grpc.Dial("localhost:50051", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("No se pudo conectar al servidor gRPC: %v", err)
	}
	defer conn.Close()

	client := pb.NewWarReportServiceClient(conn)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// NOTA: Si te marca error en los nombres de los campos,
	// revisa tu archivo wartweets.pb.go para usar las mayúsculas/minúsculas exactas.
	req := &pb.WarReportRequest{
		Country:         4,
		WarplanesInAir:  5,
		WarshipsInWater: 2,
		Timestamp:       "2026-10-17",
	}

	res, err := client.SendReport(ctx, req)
	if err != nil {
		t.Fatalf("Error al enviar el reporte gRPC: %v", err)
	}

	// Usamos los métodos getter generados por protobuf (.GetSuccess() / .GetMessage())
	// o accedemos directamente al campo si está exportado.
	t.Logf("¡Éxito! Respuesta del servidor: success = %v, message = %s", res.GetStatus(), res.GetStatus())
}
