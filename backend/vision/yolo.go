package vision

import (
	"encoding/json"
	"log"
	"semaforo/backend/traffic"
)

type Engine struct {
	controller *traffic.Controller
}

func NewEngine(ctrl *traffic.Controller) *Engine {
	return &Engine{
		controller: ctrl,
	}
}

type FramePayload struct {
	Image      string `json:"image"`
	ManualCars int    `json:"manual_cars"`
	ManualPeds int    `json:"manual_peds"`
}

func (e *Engine) ProcessFrame(message []byte) {
	// Aqui decodificamos a imagem vinda do WebSocket
	var payload FramePayload
	if err := json.Unmarshal(message, &payload); err != nil {
		log.Println("Erro ao decodificar frame:", err)
		return
	}

	// =====================================================================
	// INTEGRAÇÃO ONNX (YOLOv8)
	// Como a compilação do CGO com a DLL do ONNX é complexa para rodar
	// "out-of-the-box" sem setup prévio no Windows, esta função atua como 
	// um Wrapper. Em um ambiente de produção ONNX, faríamos:
	// 
	// 1. imgBytes, _ := base64.StdEncoding.DecodeString(payload.Image)
	// 2. tensor := imgToTensor(imgBytes)
	// 3. results := session.Run([]onnxruntime.Tensor{tensor})
	// 4. count(results, "car", "person")
	// =====================================================================

	// A IA agora roda no cliente (Edge AI no navegador), então não precisamos
	// validar a string Base64 da imagem aqui. Apenas recebemos os contadores reais.
	
	// Atualiza o controller com os dados em tempo real
	e.controller.UpdateCounts(payload.ManualCars, payload.ManualPeds)
}
