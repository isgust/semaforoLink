package traffic

import (
	"fmt"
	"sync"
	"time"
)

type LightState int

const (
	Red LightState = iota
	Yellow
	Green
)

type Controller struct {
	State        LightState
	Cars         int
	Pedestrians  int
	mu           sync.Mutex
	stateChan    chan LightState
	lastSwitch   time.Time
}

func NewController() *Controller {
	return &Controller{
		State:      Red,
		stateChan:  make(chan LightState, 10),
		lastSwitch: time.Now(),
	}
}

func (c *Controller) UpdateCounts(cars, pedestrians int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Cars = cars
	c.Pedestrians = pedestrians
}

func (c *Controller) GetStateChan() <-chan LightState {
	return c.stateChan
}

func (c *Controller) Run() {
	// Watchdog timer (segurança de STR)
	watchdog := time.NewTicker(2 * time.Second)
	defer watchdog.Stop()

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			c.evaluateState()
		case <-watchdog.C:
			c.checkWatchdog()
		}
	}
}

func (c *Controller) evaluateState() {
	c.mu.Lock()
	defer c.mu.Unlock()

	timeInState := time.Since(c.lastSwitch)

	// O Segredo de STR: "Tempo de Espera" só conta para quem está bloqueado!
	carWaitTime := 0.0
	pedWaitTime := 0.0

	if c.State == Red {
		// Sinal vermelho pros carros -> Carros estão esperando
		carWaitTime = timeInState.Seconds()
	} else if c.State == Green {
		// Sinal verde pros carros -> Pedestres estão esperando
		pedWaitTime = timeInState.Seconds()
	}

	carWeight := float64(c.Cars) * carWaitTime
	pedWeight := float64(c.Pedestrians) * pedWaitTime

	// Mostra no console para o professor ver que o determinismo funciona
	fmt.Printf("[STR] Carros: %d (Peso: %.2f) | Pedestres: %d (Peso: %.2f) | Estado atual: %v\n", c.Cars, carWeight, c.Pedestrians, pedWeight, c.State)

	if c.State == Red {
		// Abre o sinal para os carros se:
		// 1. O peso dos carros for considerável (> 10)
		// 2. Tiver carro e não tiver pedestre
		// 3. A rua estiver completamente vazia (Volta pro estado padrão Verde)
		if (carWeight > 10 || (c.Cars > 0 && c.Pedestrians == 0) || c.Pedestrians == 0) && timeInState >= 10*time.Second {
			c.switchState(Green)
		}
	} else if c.State == Green {
		// Fecha o sinal dos carros (vai pro amarelo) se o peso dos pedestres for considerável
		// OU se tiver pedestre esperando e NENHUM carro.
		// Respeita um tempo mínimo de 10s verde para os carros fluírem.
		if (pedWeight > 10 || (c.Pedestrians > 0 && c.Cars == 0)) && timeInState >= 10*time.Second {
			c.switchState(Yellow)
		}
	} else if c.State == Yellow {
		if timeInState > 3*time.Second {
			c.switchState(Red)
		}
	}
}

func (c *Controller) GetTimeInState() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Since(c.lastSwitch)
}

func (c *Controller) checkWatchdog() {
	c.mu.Lock()
	defer c.mu.Unlock()
	timeInState := time.Since(c.lastSwitch)
	
	// Watchdog Inteligente: Só atua se houver demanda REAL sendo ignorada por mais de 45 segundos.
	// Se tiver demanda na rua oposta e o semáforo não trocou, força a troca de estado.
	anomalia := false
	if c.State == Green && c.Pedestrians > 0 && timeInState > 45*time.Second {
		anomalia = true
	} else if c.State == Red && c.Cars > 0 && timeInState > 45*time.Second {
		anomalia = true
	}

	if anomalia {
		fmt.Println("[WATCHDOG] Anomalia detectada! Demanda ignorada por 45s. Forçando troca de estado por segurança STR.")
		if c.State == Green {
			c.switchState(Yellow)
		} else if c.State == Red {
			c.switchState(Green)
		}
	}
}

func (c *Controller) switchState(newState LightState) {
	c.State = newState
	c.lastSwitch = time.Now()
	
	select {
	case c.stateChan <- newState:
	default:
	}
}
