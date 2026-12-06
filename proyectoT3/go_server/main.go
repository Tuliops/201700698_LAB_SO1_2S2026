package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"

	amqp "github.com/rabbitmq/amqp091-go"
	"google.golang.org/grpc"

	pb "go_server/proto"
)

// Estructura que implementa el servidor gRPC
type server struct {
	pb.UnimplementedWarReportServiceServer
	amqpChannel *amqp.Channel
}

// Estructura del reporte para serializar a JSON en RabbitMQ
type ReportMessage struct {
	Country         string `json:"country"`
	WarplanesInAir  int32  `json:"warplanes_in_air"`
	WarshipsInWater int32  `json:"warships_in_water"`
	Timestamp       string `json:"timestamp"`
}

func (s *server) SendReport(ctx context.Context, req *pb.WarReportRequest) (*pb.WarReportResponse, error) {
	log.Printf("[gRPC] Reporte recibido -> País: %v, Aviones: %d, Barcos: %d, Timestamp: %s",
		req.GetCountry(), req.GetWarplanesInAir(), req.GetWarshipsInWater(), req.GetTimestamp())

	// Convertir el enum del país a string para la cola
	countryStr := req.GetCountry().String()

	report := ReportMessage{
		Country:         countryStr,
		WarplanesInAir:  req.GetWarplanesInAir(),
		WarshipsInWater: req.GetWarshipsInWater(),
		Timestamp:       req.GetTimestamp(),
	}

	body, err := json.Marshal(report)
	if err != nil {
		log.Printf("[ERROR] Fallo al serializar el reporte a JSON: %v", err)
		return &pb.WarReportResponse{Status: "ERROR_JSON"}, err
	}

	// Publicar el mensaje en la cola de RabbitMQ
	err = s.amqpChannel.Publish(
		"",            // exchange por defecto
		"war_reports", // nombre de la cola
		false,         // mandatory
		false,         // immediate
		amqp.Publishing{
			ContentType: "application/json",
			Body:        body,
		},
	)
	if err != nil {
		log.Printf("[ERROR] Fallo al publicar en RabbitMQ: %v", err)
		return &pb.WarReportResponse{Status: "ERROR_RABBITMQ"}, err
	}

	log.Println("[✔] Reporte publicado exitosamente en RabbitMQ.")
	return &pb.WarReportResponse{Status: "SUCCESS"}, nil
}

func main() {
	// Para probar localmente conectado a Minikube, recuerda hacer port-forward:
	// kubectl port-forward svc/rabbitmq-service 5672:5672
	amqpURL := "amqp://guest:guest@localhost:5672/"
	amqpConn, err := amqp.Dial(amqpURL)
	if err != nil {
		log.Fatalf("No se pudo conectar a RabbitMQ en %s: %v", amqpURL, err)
	}
	defer amqpConn.Close()

	ch, err := amqpConn.Channel()
	if err != nil {
		log.Fatalf("No se pudo abrir canal en RabbitMQ: %v", err)
	}
	defer ch.Close()

	// Declarar la cola de mensajes
	_, err = ch.QueueDeclare(
		"war_reports", // nombre de la cola
		true,          // durable
		false,         // auto-delete
		false,         // exclusive
		false,         // no-wait
		nil,           // arguments
	)
	if err != nil {
		log.Fatalf("No se pudo declarar la cola en RabbitMQ: %v", err)
	}
	fmt.Println("[OK] Conectado a RabbitMQ y cola 'war_reports' lista.")

	// Levantar servidor gRPC en el puerto 50051
	listener, err := net.Listen("tcp", ":50051")
	if err != nil {
		log.Fatalf("Fallo al escuchar en puerto 50051: %v", err)
	}

	s := grpc.NewServer()
	pb.RegisterWarReportServiceServer(s, &server{amqpChannel: ch})

	fmt.Println("[OK] Servidor gRPC en Go corriendo en el puerto :50051...")
	if err := s.Serve(listener); err != nil {
		log.Fatalf("Fallo el servidor gRPC: %v", err)
	}
}
