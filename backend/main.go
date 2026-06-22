package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"runtime"
	"runtime/debug"
	"sync"

	"semaforo/backend/traffic"
	"semaforo/backend/vision"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

func main() {
	// [STR] Desativando o GC Automático para Controle Determinístico
	debug.SetGCPercent(-1)
	log.Println("[GC] Automático desativado. GC rodará manualmente em momentos ociosos.")

	// Inicializa os Módulos
	ctrl := traffic.NewController()
	go ctrl.Run()

	visionEngine := vision.NewEngine(ctrl)

	// Inicia rotina para enviar estado do semáforo para todos os clientes conectados
	clients := make(map[*websocket.Conn]bool)
	var clientsMu sync.Mutex

	go func() {
		for state := range ctrl.GetStateChan() {
			stateStr := "Red"
			switch state {
			case traffic.Green:
				stateStr = "Green"
			case traffic.Yellow:
				stateStr = "Yellow"
			}

			// Aciona coleta de lixo (GC) no momento seguro: quando o sinal fecha para os carros (Fica vermelho).
			if state == traffic.Red {
				log.Println("[GC] Sinal Vermelho. Janela de tempo ociosa detectada. Rodando runtime.GC() manualmente...")
				runtime.GC()
				log.Println("[GC] Coleta de lixo concluída!")
			}

			msg, _ := json.Marshal(map[string]interface{}{
				"type":  "light_state",
				"state": stateStr,
				"cars":  ctrl.Cars,
				"peds":  ctrl.Pedestrians,
			})

			clientsMu.Lock()
			for client := range clients {
				if err := client.WriteMessage(websocket.TextMessage, msg); err != nil {
					client.Close()
					delete(clients, client)
				}
			}
			clientsMu.Unlock()
		}
	}()

	// Rota para o WebSocket (Receber frames da câmera e enviar estados do semáforo)
	http.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Println("Erro no upgrade WS:", err)
			return
		}
		defer conn.Close()

		clientsMu.Lock()
		clients[conn] = true
		clientsMu.Unlock()

		// [CORREÇÃO] Enviar o estado atual IMEDIATAMENTE quando o cliente conecta
		stateStr := "Red"
		if ctrl.State == traffic.Green {
			stateStr = "Green"
		} else if ctrl.State == traffic.Yellow {
			stateStr = "Yellow"
		}
		initMsg, _ := json.Marshal(map[string]interface{}{
			"type":  "light_state",
			"state": stateStr,
			"cars":  ctrl.Cars,
			"peds":  ctrl.Pedestrians,
		})
		conn.WriteMessage(websocket.TextMessage, initMsg)

		for {
			_, message, err := conn.ReadMessage()
			if err != nil {
				clientsMu.Lock()
				delete(clients, conn)
				clientsMu.Unlock()
				break
			}
			
			// Processa o frame que chegou do Frontend usando a IA (YOLO)
			visionEngine.ProcessFrame(message)

			// Calcular o tempo restante inviolável (Timer de 7 segmentos)
			timeInState := ctrl.GetTimeInState().Seconds()
			timeLeft := 0
			// Se for amarelo, dura 3 segundos
			if ctrl.State == traffic.Yellow {
				timeLeft = int(3.0 - timeInState)
			} else {
				// Verde e Vermelho duram 10 segundos mínimos
				timeLeft = int(10.0 - timeInState)
			}
			
			if timeLeft < 0 {
				timeLeft = 0 // Se já passou o tempo mínimo, mostra 0 (esperando demanda)
			}

			// Enviar estado atual e o timer para o client
			stateStr := "Red"
			if ctrl.State == traffic.Green {
				stateStr = "Green"
			} else if ctrl.State == traffic.Yellow {
				stateStr = "Yellow"
			}

			msg, _ := json.Marshal(map[string]interface{}{
				"type":  "light_state",
				"state": stateStr,
				"cars":  ctrl.Cars,
				"peds":  ctrl.Pedestrians,
				"timer": timeLeft,
			})
			conn.WriteMessage(websocket.TextMessage, msg)
		}
	})

	// Servir a pasta do Frontend
	fs := http.FileServer(http.Dir("./frontend"))
	http.Handle("/", fs)

	port := ":8080"
	fmt.Printf("🚦 Servidor Inteligente iniciado na porta %s\n", port)
	fmt.Printf("👉 Acesse http://localhost%s no seu navegador\n", port)
	log.Fatal(http.ListenAndServe(port, nil))
}
